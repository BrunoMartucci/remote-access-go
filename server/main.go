package main

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

type SafeConn struct {
	*websocket.Conn
	mu sync.Mutex
}

func (c *SafeConn) Write(mt int, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Conn.WriteMessage(mt, data)
}

type ControlMsg struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

var (
	clientsByID = make(map[string]*SafeConn)
	viewers     = make(map[*SafeConn]string)
	lock        sync.Mutex
)

func main() {
	http.HandleFunc("/", pageHandler)
	http.HandleFunc("/ws", wsHandler)

	log.Println("Server em http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func wsHandler(w http.ResponseWriter, r *http.Request) {
	rawConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	conn := &SafeConn{Conn: rawConn}

	defer func() {
		lock.Lock()
		delete(viewers, conn)
		for id, c := range clientsByID {
			if c == conn {
				delete(clientsByID, id)
			}
		}
		lock.Unlock()
		conn.Close()
	}()

	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			return
		}

		// ======================
		// TEXTO (JSON)
		// ======================
		if msgType == websocket.TextMessage {

			var ctrl ControlMsg
			if json.Unmarshal(data, &ctrl) == nil &&
				(ctrl.Type == "register" || ctrl.Type == "select") {

				lock.Lock()
				if ctrl.Type == "register" {
					clientsByID[ctrl.ID] = conn
					log.Println("Cliente registrado:", ctrl.ID)
				}

				if ctrl.Type == "select" {
					viewers[conn] = ctrl.ID
					log.Println("Viewer selecionou:", ctrl.ID)
				}
				lock.Unlock()
				continue
			}

			// 👉 mouse / teclado → client
			lock.Lock()
			if id, ok := viewers[conn]; ok {
				if clientConn, exists := clientsByID[id]; exists {
					clientConn.Write(websocket.TextMessage, data)
				}
			}
			lock.Unlock()
			continue
		}

		// ======================
		// BINÁRIO = FRAME
		// ======================
		lock.Lock()
		for v, id := range viewers {
			if clientsByID[id] == conn {
				v.Write(websocket.BinaryMessage, data)
			}
		}
		lock.Unlock()
	}
}

func pageHandler(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte(`
<!DOCTYPE html>
<html>
<body style="margin:0;background:black;color:white;overflow:hidden">
<div style="position:fixed;top:10px;left:10px;z-index:10">
<input id="code" placeholder="Código de acesso">
<button onclick="connect()">Conectar</button>
</div>

<img id="screen" style="width:100vw;height:100vh;object-fit:contain">

<script>
let ws = new WebSocket("ws://" + location.host + "/ws");
ws.binaryType = "arraybuffer";

const screen = document.getElementById("screen");

function connect() {
	let id = document.getElementById("code").value;
	ws.send(JSON.stringify({type:"select", id:id}));
}

ws.onmessage = e => {
	if (!(e.data instanceof ArrayBuffer)) return;
	let blob = new Blob([e.data], {type:"image/jpeg"});
	screen.src = URL.createObjectURL(blob);
};

// ==================
// CONTROLE DE MOUSE
// ==================
screen.addEventListener("mousemove", e => {
	if (ws.readyState !== 1) return;

	const rect = screen.getBoundingClientRect();
	ws.send(JSON.stringify({
		type: "mouse_move",
		x: e.clientX - rect.left,
		y: e.clientY - rect.top,
		w: rect.width,
		h: rect.height
	}));
});

screen.addEventListener("mousedown", () => {
	ws.send(JSON.stringify({type:"mouse_down"}));
});
</script>
</body>
</html>
`))
}
