package spring

import (
	"math"

	"github.com/vibrantgio/traer"
)

// The defaults are the values of the theme's tokens.Motion.SpringDefault
// preset.
const (
	DefaultStiffness = 80.0
	DefaultMass      = 1.0
)

// A zero Stiffness or Mass is replaced with the package default. A zero
// Damping is then derived as critical damping from the resolved Stiffness
// and Mass.
type Options struct {
	// The spring constant k in the damped-spring model m·ẍ = −k·x − c·ẋ.
	Stiffness float64

	// The linear damping coefficient c. Critical damping is c = 2·√(k·m):
	// below it the spring oscillates, above it the spring creeps. Zero derives
	// critical damping from the resolved Stiffness and Mass.
	Damping float64

	// The mass m of the free particle.
	Mass float64
}

// The simulation is fully deterministic: identical construction arguments
// and identical [Spring.Tick] calls produce bit-identical trajectories.
type Spring struct {
	ps     *traer.ParticleSystem
	anchor *traer.Particle
	free   *traer.Particle
}

func New(start, target float64, opts Options) *Spring {
	if opts.Stiffness == 0 {
		opts.Stiffness = DefaultStiffness
	}
	if opts.Mass == 0 {
		opts.Mass = DefaultMass
	}
	if opts.Damping == 0 {
		opts.Damping = 2 * math.Sqrt(opts.Stiffness*opts.Mass)
	}
	ps := traer.NewParticleSystem(0, 0)
	anchor := ps.NewParticle(1, target, 0, 0)
	anchor.Fixed = true
	free := ps.NewParticle(opts.Mass, start, 0, 0)
	ps.NewSpring(anchor, free, opts.Stiffness, opts.Damping, 0)
	return &Spring{ps: ps, anchor: anchor, free: free}
}

func (s *Spring) Value() float64 { return s.free.Position.X }

func (s *Spring) Velocity() float64 { return s.free.Velocity.X }

func (s *Spring) Target() float64 { return s.anchor.Position.X }

func (s *Spring) SetTarget(target float64) {
	s.anchor.Position.X = target
}

// Tick advances the simulation by 1/invDt seconds. The result is the
// particle system's activity, √(Σ |v|²) across all particles, which a
// caller can use to decide whether to schedule another frame.
func (s *Spring) Tick(invDt float64) float64 {
	return s.ps.Tick(invDt)
}

// Both the value and the velocity must be within tolerance, because a
// damped oscillator passes through the target at peak velocity on its way
// to settling.
func (s *Spring) Settled(tolerance float64) bool {
	return math.Abs(s.Value()-s.Target()) <= tolerance &&
		math.Abs(s.Velocity()) <= tolerance
}
