# Agents Instructions

Just implement requested code changes. No tests, no app runs. All this will be explicitly requested when needed.

# App Concept

The app shows a grid width/height cells, and will show the Game of Life inside it.

It will use a Websocket to connect to a webserver as a spectator and will get live updates from the server about changes. Initially will subscribe to the start region. It can navigate the region with arrow keys. Any change will subscribe to a new x,y,w,h region. The server will send live updates only for that region.

# Websocket protocol description is in:
../react-frontend/websocket-protocol.md
