package conductor

// The zero value is a valid Conductor at frame 0. A Conductor is not safe
// for concurrent use: animation state stays on the window's goroutine.
// Use one Conductor per coordinated group, ticked once per frame from
// layout.
type Conductor struct {
	frame int
}

func New() *Conductor { return &Conductor{} }

// Call it once per render-loop frame, before the participants read their
// local frame.
func (c *Conductor) Tick() { c.frame++ }

func (c *Conductor) Frame() int { return c.frame }

// offset is in frames. Before offset, Local returns 0; at the offset frame
// and after it, Local returns frame − offset.
func (c *Conductor) Local(offset int) int {
	if c.frame < offset {
		return 0
	}
	return c.frame - offset
}
