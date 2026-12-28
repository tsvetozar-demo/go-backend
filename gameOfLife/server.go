package gameOfLife

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	defaultWriteWait = 10 * time.Second
	maxMessageSize   = 1024 * 1024
	saveFilePath     = "config/save.json"
	saveDataPath     = "config/save.dat"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// The frontend may be served by Vite on a different origin during development.
	CheckOrigin: func(*http.Request) bool { return true },
}

// Region uses absolute world coordinates. Width and height are always positive.
type Region struct {
	X      lifecoord `json:"x"`
	Y      lifecoord `json:"y"`
	Width  lifecoord `json:"width"`
	Height lifecoord `json:"height"`
}

type CellChange struct {
	X     lifecoord `json:"x"`
	Y     lifecoord `json:"y"`
	Alive bool      `json:"alive"`
}

type subscription struct {
	requestID int64
	region    Region
	format    int
	nextFrame int64
}

type client struct {
	conn       *websocket.Conn
	remoteAddr string
	send       chan []byte

	mu     sync.RWMutex
	sub    *subscription
	closed bool
}

// Server owns all client subscriptions. The game loop can call BroadcastChanges
// after each generation; this package deliberately does not implement the game.
type Server struct {
	game   *Life
	gameMu sync.Mutex

	mu      sync.RWMutex
	clients map[*client]struct{}
}

func NewServer(startEntries []startEntry) *Server {
	return &Server{
		game:    NewLife(startEntries),
		clients: make(map[*client]struct{}),
	}
}

// Run advances the single shared game until ctx is cancelled.
func (s *Server) Run(ctx context.Context, step time.Duration) {
	if step <= 0 {
		step = 200 * time.Millisecond
	}
	ticker := time.NewTicker(step)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.gameMu.Lock()
			changes := s.game.NextGeneration()
			generation := s.game.Generation()
			if generation%10 == 0 {
				log.Printf("Game of Life update: life number %d", s.game.ActiveCount())
			}
			s.BroadcastChanges(changes)
			s.gameMu.Unlock()
		}
	}
}

func (s *Server) HandleHealth(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	connections := len(s.clients)
	s.mu.RUnlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"connections": connections,
	})
}

func (s *Server) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	c := &client{
		conn:       conn,
		remoteAddr: r.RemoteAddr,
		send:       make(chan []byte, 32),
	}
	s.mu.Lock()
	s.clients[c] = struct{}{}
	s.mu.Unlock()
	log.Printf("WebSocket client connected: %s", c.remoteAddr)

	go c.writePump(s.removeClient)
	c.enqueue(message{Type: "connected"})
	go s.readClient(c)
}

func (s *Server) readClient(c *client) {
	defer s.removeClient(c)

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	})

	for {
		_, payload, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		if err := s.handleMessage(c, payload); err != nil {
			c.enqueue(errorMessage(err.Error()))
		}
	}
}

func (s *Server) handleMessage(c *client, payload []byte) error {
	var command struct {
		Type      string      `json:"type"`
		RequestID *int64      `json:"requestId"`
		FrameID   *int64      `json:"frameId"`
		X         *lifecoord  `json:"x"`
		Y         *lifecoord  `json:"y"`
		Width     *lifecoord  `json:"width"`
		Height    *lifecoord  `json:"height"`
		Format    *int        `json:"format"`
		Life      *[][2]int64 `json:"life"`
	}
	if err := json.Unmarshal(payload, &command); err != nil {
		return fmt.Errorf("Invalid JSON")
	}
	if command.Type == "" {
		return fmt.Errorf("Invalid message format")
	}

	switch command.Type {
	case "subscribe":
		return s.subscribe(c, command.RequestID, command.X, command.Y, command.Width, command.Height, command.Format)
	case "newlife":
		if command.Life == nil || command.X == nil || command.Y == nil {
			return fmt.Errorf("Invalid life")
		}
		return s.newLife(*command.Life, *command.X, *command.Y)
	case "save":
		return s.saveLife()
	case "load":
		return s.loadLife()
	case "unsubscribe":
		c.mu.Lock()
		c.sub = nil
		c.mu.Unlock()
		c.enqueue(message{Type: "unsubscribed"})
		return nil
	case "ping":
		c.enqueue(message{Type: "pong"})
		return nil
	case "ack":
		if command.FrameID == nil {
			return fmt.Errorf("Invalid frameId")
		}
		return nil
	default:
		return fmt.Errorf("Unknown command: %s", command.Type)
	}
}

func (s *Server) newLife(cells [][2]int64, x, y lifecoord) error {
	s.gameMu.Lock()
	defer s.gameMu.Unlock()

	changes := s.game.AddLife(cells, x, y)
	s.BroadcastChanges(changes)
	return nil
}

func (s *Server) saveLife() error {
	s.gameMu.Lock()
	defer s.gameMu.Unlock()

	if err := s.game.SaveBinary(saveDataPath); err != nil {
		return err
	}
	return s.game.Save(saveFilePath)
}

func (s *Server) loadLife() error {
	s.gameMu.Lock()
	defer s.gameMu.Unlock()

	changes, binaryErr := s.game.LoadBinary(saveDataPath)
	if binaryErr != nil {
		var jsonErr error
		changes, jsonErr = s.game.Load(saveFilePath)
		if jsonErr != nil {
			return fmt.Errorf("load binary save: %v; load JSON save: %w", binaryErr, jsonErr)
		}
	}
	s.BroadcastChanges(changes)
	return nil
}

func (s *Server) subscribe(c *client, requestID *int64, x, y, width, height *lifecoord, format *int) error {
	if requestID == nil {
		return fmt.Errorf("Invalid requestId")
	}
	if x == nil || y == nil || width == nil || height == nil ||
		*width == 0 || *height == 0 {
		return fmt.Errorf("Invalid region")
	}

	selectedFormat := 0
	if format != nil {
		if *format < 1 || *format > 4 {
			return fmt.Errorf("Invalid format")
		}
		selectedFormat = int(*format)
	}

	sub := &subscription{
		requestID: *requestID,
		region:    Region{X: *x, Y: *y, Width: *width, Height: *height},
		format:    selectedFormat,
		nextFrame: 1,
	}
	s.gameMu.Lock()
	defer s.gameMu.Unlock()
	c.mu.Lock()
	c.sub = sub
	c.mu.Unlock()
	snapshot := aliveBitmask(s.game.ActiveSnapshot(), sub.region)
	log.Printf(
		"WebSocket client subscribed: %s request %d region x=%d y=%d width=%d height=%d",
		c.remoteAddr,
		*requestID,
		*x,
		*y,
		*width,
		*height,
	)

	c.enqueue(message{Type: "subscribed", RequestID: requestID})
	c.enqueue(message{
		Type:      "snapshot",
		RequestID: requestID,
		X:         x,
		Y:         y,
		Width:     width,
		Height:    height,
		Format:    4,
		Changes:   snapshot,
	})
	return nil
}

// BroadcastChanges sends only changes inside each client's current region.
// It is safe to call concurrently with connection and subscription changes.
func (s *Server) BroadcastChanges(changes []CellChange) {
	if len(changes) == 0 {
		return
	}

	s.mu.RLock()
	clients := make([]*client, 0, len(s.clients))
	for c := range s.clients {
		clients = append(clients, c)
	}
	s.mu.RUnlock()

	for _, c := range clients {
		c.mu.Lock()
		if c.sub == nil {
			c.mu.Unlock()
			continue
		}
		sub := *c.sub
		visible := changesInRegion(changes, sub.region)
		if len(visible) == 0 {
			c.mu.Unlock()
			continue
		}
		frameID := sub.nextFrame
		c.sub.nextFrame++
		c.mu.Unlock()

		var active map[LifeCell]struct{}
		if sub.format == 4 {
			active = s.game.ActiveSnapshot()
		}
		formatted := formatChanges(visible, sub.region, sub.format, active)
		c.enqueue(message{
			Type:      "update",
			RequestID: &sub.requestID,
			FrameID:   &frameID,
			Format:    formatted.format,
			Changes:   formatted.changes,
		})
	}
}

func changesInRegion(changes []CellChange, region Region) []CellChange {
	result := make([]CellChange, 0, len(changes))
	for _, change := range changes {
		if _, ok := regionOffset(change.X, region.X, region.Width); !ok {
			continue
		}
		if _, ok := regionOffset(change.Y, region.Y, region.Height); !ok {
			continue
		}
		result = append(result, change)
	}
	return result
}

// regionOffset returns a coordinate's row/column offset from the region start.
// lifecoord arithmetic wraps at 2^32, matching the toroidal universe.
func regionOffset(coordinate, start, size lifecoord) (lifecoord, bool) {
	offset := coordinate - start
	return offset, offset < size
}

type formattedChanges struct {
	format  int
	changes any
}

func formatChanges(changes []CellChange, region Region, requested int, active map[LifeCell]struct{}) formattedChanges {
	format := requested
	if format == 0 {
		format = 3
	}
	switch format {
	case 1:
		return formattedChanges{format: 1, changes: changes}
	case 2:
		dead := make([][2]lifecoord, 0)
		alive := make([][2]lifecoord, 0)
		for _, c := range changes {
			if c.Alive {
				alive = append(alive, [2]lifecoord{c.X, c.Y})
			} else {
				dead = append(dead, [2]lifecoord{c.X, c.Y})
			}
		}
		return formattedChanges{format: 2, changes: [2][][2]lifecoord{dead, alive}}
	case 3:
		mask := make([]bool, int(region.Width)*int(region.Height))
		valuesByIndex := make(map[int]bool, len(changes))
		for _, c := range changes {
			x, xOK := regionOffset(c.X, region.X, region.Width)
			y, yOK := regionOffset(c.Y, region.Y, region.Height)
			if !xOK || !yOK {
				continue
			}
			index := y*region.Width + x
			mask[int(index)] = true
			valuesByIndex[int(index)] = c.Alive
		}
		values := make([]bool, 0, len(valuesByIndex))
		for index, changed := range mask {
			if changed {
				values = append(values, valuesByIndex[index])
			}
		}
		return formattedChanges{format: 3, changes: [2]string{bitsToHex(mask), bitsToHex(values)}}
	case 4:
		return formattedChanges{format: 4, changes: aliveBitmask(active, region)}
	default:
		return formattedChanges{changes: changes}
	}
}

// aliveBitmask returns one bit for every cell in the subscribed region. Bits
// are ordered by row, then column, and are packed low-endian within each hex
// digit.
func aliveBitmask(active map[LifeCell]struct{}, region Region) string {
	cellCount := region.Width * region.Height
	values := make([]bool, int(cellCount))

	for cell := range active {
		x, xOK := regionOffset(cell.X, region.X, region.Width)
		y, yOK := regionOffset(cell.Y, region.Y, region.Height)
		if !xOK || !yOK {
			continue
		}

		values[int(y*region.Width+x)] = true
	}

	return bitsToHex(values)
}

func bitsToHex(bits []bool) string {
	result := make([]byte, (len(bits)+3)/4)
	for i, bit := range bits {
		if bit {
			result[i/4] |= 1 << (i % 4)
		}
	}
	for i, value := range result {
		if value < 10 {
			result[i] = '0' + value
		} else {
			result[i] = 'A' + value - 10
		}
	}
	return string(result)
}

func (s *Server) removeClient(c *client) {
	s.mu.Lock()
	if _, exists := s.clients[c]; exists {
		delete(s.clients, c)
		log.Printf("WebSocket client disconnected: %s", c.remoteAddr)
		c.mu.Lock()
		if !c.closed {
			c.closed = true
			close(c.send)
		}
		c.mu.Unlock()
	}
	s.mu.Unlock()
	_ = c.conn.Close()
}

func (c *client) enqueue(v message) {
	payload, err := json.Marshal(v)
	if err != nil {
		return
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return
	}
	select {
	case c.send <- payload:
	default:
		// A client that cannot consume updates is disconnected by writePump.
		_ = c.conn.Close()
	}
}

func (c *client) writePump(remove func(*client)) {
	for payload := range c.send {
		if err := c.conn.SetWriteDeadline(time.Now().Add(defaultWriteWait)); err != nil {
			remove(c)
			return
		}
		if err := c.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
			remove(c)
			return
		}
	}
}

type message struct {
	Type      string     `json:"type"`
	RequestID *int64     `json:"requestId,omitempty"`
	FrameID   *int64     `json:"frameId,omitempty"`
	X         *lifecoord `json:"x,omitempty"`
	Y         *lifecoord `json:"y,omitempty"`
	Width     *lifecoord `json:"width,omitempty"`
	Height    *lifecoord `json:"height,omitempty"`
	Cells     any        `json:"cells,omitempty"`
	Format    int        `json:"format,omitempty"`
	Changes   any        `json:"changes,omitempty"`
	Message   string     `json:"message,omitempty"`
}

func errorMessage(text string) message {
	return message{Type: "error", Message: text}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}
