package gameOfLife

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"sync"
)

type lifecoord uint64

func (l lifecoord) MarshalJSON() ([]byte, error) {
	if uint64(l) <= uint64(1<<32-1) {
		return []byte(strconv.FormatUint(uint64(l), 10)), nil
	}
	return json.Marshal(strconv.FormatUint(uint64(l), 10))
}

func (l *lifecoord) UnmarshalJSON(data []byte) error {
	// Try string first.
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return err
		}
		*l = lifecoord(v)
		return nil
	}

	// Otherwise, try a JSON number.
	var v uint64
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}

	*l = lifecoord(v)
	return nil
}

// LifeCell is a coordinate in the 2^64 by 2^64 toroidXal universe.
type LifeCell struct {
	X lifecoord `json:"x"`
	Y lifecoord `json:"y"`
}

// Life stores only living cells. Dead cells are never stored in the universe.
type Life struct {
	mu         sync.RWMutex
	active     map[LifeCell]struct{}
	generation uint64
}

const lifeBinaryMagic = "M2MLIFE\x01"

// NewLife creates eight separated Gosper glider guns (288 living cells)
// around the center of the universe.
func NewLife(startEntries []startEntry) *Life {
	life := &Life{active: make(map[LifeCell]struct{}, 288)}
	center := lifecoord(10)
	if startEntries == nil {
		startEntries = []startEntry{
			{50, 50, &gosperGliderGun},
		}
	}

	for _, offset := range startEntries {
		for _, cell := range *offset.lifeForm {
			life.active[LifeCell{
				X: center + lifecoord(offset.x+lifecoord(cell.x)),
				Y: center + lifecoord(offset.y+lifecoord(cell.y)),
			}] = struct{}{}
		}
	}
	return life
}

// NewLifeWithCells is useful for loading a saved state or constructing a
// deterministic small pattern. Duplicate cells are naturally collapsed.
func NewLifeWithCells(cells []LifeCell) *Life {
	active := make(map[LifeCell]struct{}, len(cells))
	for _, cell := range cells {
		active[cell] = struct{}{}
	}
	return &Life{active: active}
}

// AddLife adds relative cell coordinates at an absolute, toroidal origin and
// returns the cells that changed from dead to alive.
func (l *Life) AddLife(cells [][2]int64, x, y lifecoord) []CellChange {
	l.mu.Lock()
	defer l.mu.Unlock()

	changes := make([]CellChange, 0, len(cells))
	for _, cell := range cells {
		worldCell := LifeCell{
			X: x + lifecoord(cell[0]),
			Y: y + lifecoord(cell[1]),
		}
		if _, exists := l.active[worldCell]; exists {
			continue
		}

		l.active[worldCell] = struct{}{}
		changes = append(changes, CellChange{
			X:     worldCell.X,
			Y:     worldCell.Y,
			Alive: true,
		})
	}

	return changes
}

// NextGeneration advances Conway's Game of Life. lifecoord arithmetic gives the
// required toroidal wrap at both universe edges.
func (l *Life) NextGeneration() []CellChange {
	l.mu.Lock()
	defer l.mu.Unlock()

	neighborCount := make(map[LifeCell]uint8, len(l.active)*8)
	for cell := range l.active {
		for dy := int64(-1); dy <= 1; dy++ {
			for dx := int64(-1); dx <= 1; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				neighborCount[LifeCell{
					X: cell.X + lifecoord(dx),
					Y: cell.Y + lifecoord(dy),
				}]++
			}
		}
	}

	next := make(map[LifeCell]struct{}, len(l.active))
	for cell, count := range neighborCount {
		_, alive := l.active[cell]
		if count == 3 || (alive && count == 2) {
			next[cell] = struct{}{}
		}
	}

	changes := make([]CellChange, 0)
	for cell := range l.active {
		if _, stillAlive := next[cell]; !stillAlive {
			changes = append(changes, CellChange{X: cell.X, Y: cell.Y, Alive: false})
		}
	}
	for cell := range next {
		if _, wasAlive := l.active[cell]; !wasAlive {
			changes = append(changes, CellChange{X: cell.X, Y: cell.Y, Alive: true})
		}
	}

	l.active = next
	l.generation++
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].Y != changes[j].Y {
			return changes[i].Y < changes[j].Y
		}
		return changes[i].X < changes[j].X
	})
	return changes
}

func (l *Life) Snapshot(region Region) []CellChange {
	l.mu.RLock()
	defer l.mu.RUnlock()

	cells := make([]CellChange, 0)
	for cell := range l.active {
		if _, ok := regionOffset(cell.X, region.X, region.Width); !ok {
			continue
		}
		if _, ok := regionOffset(cell.Y, region.Y, region.Height); !ok {
			continue
		}
		cells = append(cells, CellChange{X: cell.X, Y: cell.Y, Alive: true})
	}
	sort.Slice(cells, func(i, j int) bool {
		if cells[i].Y != cells[j].Y {
			return cells[i].Y < cells[j].Y
		}
		return cells[i].X < cells[j].X
	})
	return cells
}

func (l *Life) ActiveSnapshot() map[LifeCell]struct{} {
	l.mu.RLock()
	defer l.mu.RUnlock()

	active := make(map[LifeCell]struct{}, len(l.active))
	for cell := range l.active {
		active[cell] = struct{}{}
	}
	return active
}

func (l *Life) Save(path string) error {
	active := l.ActiveSnapshot()
	cells := make([]LifeCell, 0, len(active))
	for cell := range active {
		cells = append(cells, cell)
	}
	sort.Slice(cells, func(i, j int) bool {
		if cells[i].Y != cells[j].Y {
			return cells[i].Y < cells[j].Y
		}
		return cells[i].X < cells[j].X
	})

	data, err := json.MarshalIndent(cells, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal life: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write life file: %w", err)
	}
	return nil
}

func (l *Life) SaveBinary(path string) error {
	active := l.ActiveSnapshot()
	cells := make([]LifeCell, 0, len(active))
	for cell := range active {
		cells = append(cells, cell)
	}
	sort.Slice(cells, func(i, j int) bool {
		if cells[i].Y != cells[j].Y {
			return cells[i].Y < cells[j].Y
		}
		return cells[i].X < cells[j].X
	})

	data := make([]byte, len(lifeBinaryMagic)+8+len(cells)*16)
	copy(data, lifeBinaryMagic)
	binary.LittleEndian.PutUint64(data[len(lifeBinaryMagic):], uint64(len(cells)))
	for i, cell := range cells {
		offset := len(lifeBinaryMagic) + 8 + i*16
		binary.LittleEndian.PutUint64(data[offset:], uint64(cell.X))
		binary.LittleEndian.PutUint64(data[offset+8:], uint64(cell.Y))
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write binary life file: %w", err)
	}
	return nil
}

func (l *Life) Load(path string) ([]CellChange, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read life file: %w", err)
	}

	var cells []LifeCell
	if err := json.Unmarshal(data, &cells); err != nil {
		return nil, fmt.Errorf("parse life file: %w", err)
	}

	return l.replaceActive(cells), nil
}

func (l *Life) LoadBinary(path string) ([]CellChange, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read binary life file: %w", err)
	}

	headerSize := len(lifeBinaryMagic) + 8
	if len(data) < headerSize || !bytes.Equal(data[:len(lifeBinaryMagic)], []byte(lifeBinaryMagic)) {
		return nil, fmt.Errorf("invalid binary life file header")
	}

	count := binary.LittleEndian.Uint64(data[len(lifeBinaryMagic):])
	dataSize := len(data) - headerSize
	if count > uint64(dataSize/16) || headerSize+int(count)*16 != len(data) {
		return nil, fmt.Errorf("invalid binary life file size")
	}

	cells := make([]LifeCell, int(count))
	for i := range cells {
		offset := headerSize + i*16
		cells[i] = LifeCell{
			X: lifecoord(binary.LittleEndian.Uint64(data[offset:])),
			Y: lifecoord(binary.LittleEndian.Uint64(data[offset+8:])),
		}
	}

	return l.replaceActive(cells), nil
}

func (l *Life) replaceActive(cells []LifeCell) []CellChange {
	next := make(map[LifeCell]struct{}, len(cells))
	for _, cell := range cells {
		next[cell] = struct{}{}
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	changes := make([]CellChange, 0, len(l.active)+len(next))
	for cell := range l.active {
		if _, stillAlive := next[cell]; !stillAlive {
			changes = append(changes, CellChange{X: cell.X, Y: cell.Y, Alive: false})
		}
	}
	for cell := range next {
		if _, wasAlive := l.active[cell]; !wasAlive {
			changes = append(changes, CellChange{X: cell.X, Y: cell.Y, Alive: true})
		}
	}

	l.active = next
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].Y != changes[j].Y {
			return changes[i].Y < changes[j].Y
		}
		return changes[i].X < changes[j].X
	})
	return changes
}

func (l *Life) Generation() uint64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.generation
}

func (l *Life) ActiveCount() uint64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return uint64(len(l.active))
}
