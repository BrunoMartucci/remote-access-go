package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"math/rand"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kbinani/screenshot"
)

type ControlMsg struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type MouseEvent struct {
	Type string  `json:"type"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

var writeMu sync.Mutex // 🔒 mutex para escrita no websocket

func main() {
	rand.Seed(time.Now().UnixNano())
	id := fmt.Sprintf("%06d", rand.Intn(1000000))

	fmt.Println("Código de acesso:", id)

	conn, _, err := websocket.DefaultDialer.Dial(
		"ws://192.168.0.155:8080/ws", // 👈 IP DO SERVER
		nil,
	)
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	// registra o client
	msg, _ := json.Marshal(ControlMsg{
		Type: "register",
		ID:   id,
	})

	writeMu.Lock()
	conn.WriteMessage(websocket.TextMessage, msg)
	writeMu.Unlock()

	// envia tela em paralelo
	go sendScreen(conn)

	// recebe comandos (mouse)
	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			return
		}

		fmt.Println("RECEBIDO DO SERVER:", string(data))

		if msgType != websocket.TextMessage {
			continue
		}

		var ev MouseEvent
		if json.Unmarshal(data, &ev) != nil {
			continue
		}

		screen := screenshot.GetDisplayBounds(0)

		switch ev.Type {
		case "mouse_move":
			x := int(ev.X / ev.W * float64(screen.Dx()))
			y := int(ev.Y / ev.H * float64(screen.Dy()))
			moveMouse(x, y)

		case "mouse_down":
			mouseClick()
		}
	}
}

func sendScreen(conn *websocket.Conn) {
	for {
		bounds := screenshot.GetDisplayBounds(0)
		img, err := screenshot.CaptureRect(bounds)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}

		var buf bytes.Buffer
		jpeg.Encode(&buf, img, &jpeg.Options{Quality: 60})

		writeMu.Lock()
		conn.WriteMessage(websocket.BinaryMessage, buf.Bytes())
		writeMu.Unlock()

		time.Sleep(120 * time.Millisecond)
	}
}
