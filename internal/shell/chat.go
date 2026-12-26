package shell

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"derslik/internal/protocol"
	"derslik/internal/student"
)

const eventChat = "chat:state"

// ChatPage lets the chat window show the hand and the messages, and send.
// Everything goes to the teacher; nothing is kept on disk.
type ChatPage struct {
	chat   *student.Chat
	app    *application.App
	window *application.WebviewWindow
}

func (p *ChatPage) State() student.ChatState { return p.chat.State() }

// Send writes to "teacher" or to "class".
func (p *ChatPage) Send(to, text string) error {
	if to != protocol.ChatToTeacher && to != protocol.ChatToClass {
		return nil
	}
	return p.chat.Send(to, text)
}

// Raise puts the hand up or down.
func (p *ChatPage) Raise(up bool) { p.chat.Raise(up) }

// Read says that the window shows everything.
func (p *ChatPage) Read() { p.chat.MarkRead() }

func (p *ChatPage) Close() { p.window.Hide() }

const (
	chatWidth  = 400
	chatHeight = 560
)

// open makes the window once the application and the agent exist.
func (p *ChatPage) open(app *application.App, chat *student.Chat) {
	p.app, p.chat = app, chat
	p.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "chat", Title: "Sohbet", URL: "/?view=chat",
		Width: chatWidth, Height: chatHeight, MinWidth: 320, MinHeight: 360,
		Hidden: true, DefaultContextMenuDisabled: true,
		BackgroundColour: application.NewRGB(255, 255, 255),
	})
	p.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		p.window.Hide()
	})
}

// changed passes a new state to the window.
func (p *ChatPage) changed(s student.ChatState) {
	if p.app != nil {
		p.app.Event.Emit(eventChat, s)
	}
}

// show brings the window up, in the bottom right corner the first time.
func (p *ChatPage) show() {
	if !p.window.IsVisible() {
		if sc := p.app.Screen.GetPrimary(); sc != nil {
			a := sc.WorkArea
			p.window.SetPosition(a.X+a.Width-chatWidth-16, a.Y+a.Height-chatHeight-16)
		}
		p.window.Show()
	}
	if p.window.IsMinimised() {
		p.window.UnMinimise()
	}
	p.window.Focus()
	p.chat.MarkRead()
}
