package panel

import (
	"testing"

	"github.com/only-ports/hopium/internal/api"
)

func TestStepped(t *testing.T) {
	var steps []api.JobStep
	add := func(now int64, code string) { steps = stepped(steps, now, code, map[string]string{"n": code}) }
	add(1, "upload")
	add(2, "upload")
	add(3, "restart")
	add(4, "ports")
	add(5, "back")
	steps = ended(steps, 6, true)
	if len(steps) != 4 || steps[0].Ended != 3 || !steps[2].IsTrouble || steps[3].IsTrouble || steps[3].Ended != 6 {
		t.Errorf("%+v", steps)
	}
	steps = nil
	add(1, "lists")
	add(2, "lists-wait")
	add(3, "lists")
	steps = ended(steps, 4, false)
	if len(steps) != 2 || steps[0].Code != "lists-wait" || !steps[0].IsTrouble || steps[1].IsTrouble {
		t.Errorf("%+v", steps)
	}
}
