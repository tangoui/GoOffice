package speech

import (
	"context"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

type dispatcherAPI struct {
	open                  func(string, string, string, int32) unsafe.Pointer
	close                 func(unsafe.Pointer)
	say                   func(unsafe.Pointer, int32, string) int32
	pause, resume, cancel func(unsafe.Pointer) int32
	rate, notification    func(unsafe.Pointer, int32) int32
}

var dispatcher = sync.OnceValue(func() *dispatcherAPI {
	library, err := purego.Dlopen("libspeechd.so.2", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	api := &dispatcherAPI{}
	for _, item := range []struct {
		symbol string
		target any
	}{
		{"spd_open", &api.open}, {"spd_close", &api.close}, {"spd_say", &api.say},
		{"spd_pause", &api.pause}, {"spd_resume", &api.resume}, {"spd_cancel", &api.cancel},
		{"spd_set_voice_rate", &api.rate}, {"spd_set_notification_on", &api.notification},
	} {
		method, err := purego.Dlsym(library, item.symbol)
		if err != nil {
			_ = purego.Dlclose(library)
			return nil
		}
		purego.RegisterFunc(item.target, method)
	}
	return api
})

var speechGate = make(chan struct{}, 1)
var activeNotice atomic.Pointer[chan uintptr]
var dispatcherCallback = sync.OnceValue(func() uintptr {
	return purego.NewCallback(func(message, _ uintptr, _ int32) {
		if output := activeNotice.Load(); output != nil {
			select {
			case *output <- message:
			default:
			}
		}
	})
})

func SystemVoice(ctx context.Context, text string, controls func() Controls) error {
	select {
	case speechGate <- struct{}{}:
		defer func() { <-speechGate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	api := dispatcher()
	if api == nil {
		return ErrUnavailable
	}
	conn := api.open("OnePage Office", "Read Aloud", "onepage-office", 1) // SPD_MODE_THREADED
	if conn == nil {
		return ErrUnavailable
	}
	defer api.close(conn)
	notifications := make(chan uintptr, 4)
	activeNotice.Store(&notifications)
	defer activeNotice.Store(nil)
	// SPDConnection starts with six public callback pointers. End and cancel
	// occupy the second and third slots in libspeechd.so.2's public ABI.
	callbacks := (*[6]uintptr)(conn)
	callbacks[1], callbacks[2] = dispatcherCallback(), dispatcherCallback()
	if api.notification(conn, 2|8) < 0 {
		return ErrUnavailable
	}
	if api.rate(conn, int32(math.Round(100*math.Log2(controls().Rate)))) < 0 {
		return ErrUnavailable
	}
	id := api.say(conn, 3, strings.ReplaceAll(text, "\x00", "")) // SPD_TEXT
	if id < 0 {
		return ErrUnavailable
	}
	defer api.cancel(conn)
	return monitor(ctx, controls, func() (bool, error) {
		select {
		case finished := <-notifications:
			return finished == uintptr(id), nil
		default:
			return false, nil
		}
	}, func(paused bool) error {
		status := int32(0)
		if paused {
			status = api.pause(conn)
		} else {
			status = api.resume(conn)
		}
		if status < 0 {
			return ErrUnavailable
		}
		return nil
	})
}
