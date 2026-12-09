// Package speech sequences utterances using the host's speech synthesizer.
package speech

import (
	"context"
	"errors"
	"time"
)

var ErrUnavailable = errors.New("system speech synthesizer is unavailable")

type Sentence struct{ Text string }

type Controls struct {
	Rate   float64
	Paused bool
}

type Synthesizer func(context.Context, string, func() Controls) error

func Read(ctx context.Context, sentences []Sentence, speak Synthesizer, controls func() Controls, current func(int)) error {
	ticker := time.NewTicker(35 * time.Millisecond)
	defer ticker.Stop()
	for i, sentence := range sentences {
		for controls().Paused {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		current(i)
		if err := speak(ctx, sentence.Text, controls); err != nil {
			return err
		}
	}
	return nil
}

// monitor handles pause and cancellation on the same thread as the platform voice.
func monitor(ctx context.Context, controls func() Controls, done func() (bool, error), pause func(bool) error) error {
	tick := time.NewTicker(35 * time.Millisecond)
	defer tick.Stop()
	paused := false
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
			if next := controls().Paused; next != paused {
				if err := pause(next); err != nil {
					return err
				}
				paused = next
			}
			if finished, err := done(); finished || err != nil {
				return err
			}
		}
	}
}
