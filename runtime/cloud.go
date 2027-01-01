package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/coder/websocket"
)

const cloudLimit = 64 << 10

type CloudConfig struct {
	URL, Project, User string
	Slots              []CloudSlot
}

type CloudSlot struct {
	Name string
	Slot int
	List bool
}

type cloudMessage struct {
	Method  string          `json:"method"`
	Project string          `json:"project_id,omitempty"`
	User    string          `json:"user,omitempty"`
	Name    string          `json:"name,omitempty"`
	Value   json.RawMessage `json:"value,omitempty"`
}

type cloudField struct {
	CloudSlot
	last  Value
	items List
}

type cloudSession struct {
	cancel   context.CancelFunc
	fields   map[string]*cloudField
	incoming chan cloudMessage
	outgoing chan cloudMessage
	errors   chan error
}

func (world *World) startCloud() {
	config := world.cloudConfig
	if config.URL == "" || config.Project == "" || len(config.Slots) == 0 {
		return
	}
	session := &cloudSession{fields: make(map[string]*cloudField), incoming: make(chan cloudMessage, 16), outgoing: make(chan cloudMessage, 16), errors: make(chan error, 1)}
	for _, slot := range config.Slots {
		field := &cloudField{CloudSlot: slot}
		if slot.List {
			field.items = slices.Clone(world.Stage.Lists[slot.Slot])
		} else {
			field.last = world.Stage.Vars[slot.Slot]
		}
		session.fields[slot.Name] = field
	}
	ctx, cancel := context.WithCancel(world.ctx)
	session.cancel = cancel
	world.cloud = session
	go session.run(ctx, config)
}

func (session *cloudSession) report(err error) {
	select {
	case session.errors <- err:
	default:
	}
}

func (session *cloudSession) receive(world *World) {
	select {
	case err := <-session.errors:
		if world.OnCloudError != nil {
			world.OnCloudError(err)
		}
	default:
	}
	for range cap(session.incoming) {
		select {
		case message := <-session.incoming:
			field := session.fields[message.Name]
			if field == nil || message.Method != "set" || (message.Project != "" && message.Project != world.cloudConfig.Project) {
				continue
			}
			if field.List {
				var items []string
				if json.Unmarshal(message.Value, &items) != nil || items == nil || len(items) > 4096 {
					continue
				}
				list := make(List, len(items))
				for index, item := range items {
					list[index] = Str(item)
				}
				field.items = slices.Clone(list)
				world.Stage.Lists[field.Slot] = list
			} else {
				var text string
				if len(message.Value) == 0 || message.Value[0] != '"' || json.Unmarshal(message.Value, &text) != nil {
					continue
				}
				field.last = Str(text)
				world.Stage.Vars[field.Slot] = field.last
			}
		default:
			return
		}
	}
}

func (session *cloudSession) publish(stage *Target) {
	for name, field := range session.fields {
		var raw []byte
		if field.List {
			list := stage.Lists[field.Slot]
			if len(list) > 4096 || slices.Equal(field.items, list) {
				continue
			}
			items := make([]string, len(list))
			size := 0
			for index, item := range list {
				items[index] = item.String()
				size += len(items[index])
				if size > cloudLimit {
					break
				}
			}
			if size > cloudLimit {
				continue
			}
			raw, _ = json.Marshal(items)
		} else {
			value := stage.Vars[field.Slot]
			if field.last == value || len(value.String()) > cloudLimit {
				continue
			}
			raw, _ = json.Marshal(value.String())
		}
		if len(raw) > cloudLimit {
			continue
		}
		select {
		case session.outgoing <- cloudMessage{Method: "set", Name: name, Value: raw}:
			if field.List {
				field.items = slices.Clone(stage.Lists[field.Slot])
			} else {
				field.last = stage.Vars[field.Slot]
			}
		default:
			return
		}
	}
}

func (session *cloudSession) run(ctx context.Context, config CloudConfig) {
	var pending cloudMessage
	for ctx.Err() == nil {
		session.connect(ctx, config, &pending)
		if ctx.Err() != nil {
			return
		}
		session.report(errors.New("cloud connection unavailable; retrying"))
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (session *cloudSession) connect(parent context.Context, config CloudConfig, pending *cloudMessage) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	dial, stop := context.WithTimeout(ctx, 10*time.Second)
	conn, _, err := websocket.Dial(dial, config.URL, nil)
	stop()
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(cloudLimit)
	write := func(message cloudMessage) error {
		message.Project, message.User = config.Project, config.User
		data, err := json.Marshal(message)
		if err != nil {
			return err
		}
		if len(data) >= cloudLimit {
			session.report(errors.New("cloud message exceeds 64 KiB"))
			return nil
		}
		deadline, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		return conn.Write(deadline, websocket.MessageText, append(data, '\n'))
	}
	if write(cloudMessage{Method: "handshake"}) != nil {
		return
	}
	go func() {
		defer cancel()
		for {
			kind, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if kind != websocket.MessageText {
				continue
			}
			for line := range bytes.SplitSeq(data, []byte{'\n'}) {
				var message cloudMessage
				if json.Unmarshal(line, &message) != nil || message.Method != "set" {
					continue
				}
				select {
				case session.incoming <- message:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	for {
		if pending.Method == "" {
			select {
			case <-ctx.Done():
				return
			case *pending = <-session.outgoing:
			}
		}
		if write(*pending) != nil {
			return
		}
		*pending = cloudMessage{}
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}
