package spring_test

import (
	"math"
	"testing"

	"github.com/vibrantgio/effects/spring"
)

func criticalDamping(k, m float64) float64 {
	return 2 * math.Sqrt(k*m)
}

// Critical damping at k=20, m=1 puts the settling time at about 2 s; 200
// ticks at invDt=60 simulate about 3.33 s, which leaves margin. The
// tolerances are tight enough to fail on a non-converging integrator step,
// and loose enough not to depend on the exact bit pattern of velocity-Verlet
// rounding.
func TestSpringSettlesWithinToleranceUnderFixedSeed(t *testing.T) {
	const (
		start  = 0.0
		target = 1.0
		k      = 20.0
		m      = 1.0
		invDt  = 60.0
		ticks  = 200
		posTol = 0.005
		velTol = 0.05
	)
	sp := spring.New(start, target, spring.Options{
		Stiffness: k,
		Damping:   criticalDamping(k, m),
		Mass:      m,
	})
	for range ticks {
		sp.Tick(invDt)
	}
	if got := math.Abs(sp.Value() - target); got > posTol {
		t.Errorf("|value - target| = %v after %d ticks, want <= %v (value=%v)",
			got, ticks, posTol, sp.Value())
	}
	if got := math.Abs(sp.Velocity()); got > velTol {
		t.Errorf("|velocity| = %v after %d ticks, want <= %v", got, ticks, velTol)
	}
	if !sp.Settled(posTol) {
		t.Errorf("Settled(%v) = false after %d ticks; value=%v, velocity=%v",
			posTol, ticks, sp.Value(), sp.Velocity())
	}
}

func TestSpringDeterminism(t *testing.T) {
	opts := spring.Options{Stiffness: 20, Damping: criticalDamping(20, 1), Mass: 1}
	a := spring.New(0, 1, opts)
	b := spring.New(0, 1, opts)
	for n := range 200 {
		a.Tick(60)
		b.Tick(60)
		if a.Value() != b.Value() {
			t.Fatalf("nondeterminism: frame %d, a.Value=%v b.Value=%v", n, a.Value(), b.Value())
		}
		if a.Velocity() != b.Velocity() {
			t.Fatalf("nondeterminism: frame %d, a.Vel=%v b.Vel=%v", n, a.Velocity(), b.Velocity())
		}
	}
}

// The test guards a regression where numerical drift in the integrator
// re-energises a settled system.
func TestSpringStaysSettled(t *testing.T) {
	sp := spring.New(0, 1, spring.Options{
		Stiffness: 20, Damping: criticalDamping(20, 1), Mass: 1,
	})
	for range 200 {
		sp.Tick(60)
	}
	if !sp.Settled(0.005) {
		t.Fatalf("did not settle in setup; value=%v vel=%v", sp.Value(), sp.Velocity())
	}
	for n := range 600 {
		sp.Tick(60)
		if !sp.Settled(0.01) {
			t.Errorf("settled spring drifted out of tolerance at extra frame %d: value=%v vel=%v",
				n, sp.Value(), sp.Velocity())
		}
	}
}

func TestSpringSetTargetMidFlight(t *testing.T) {
	sp := spring.New(0, 1, spring.Options{
		Stiffness: 20, Damping: criticalDamping(20, 1), Mass: 1,
	})
	for range 30 {
		sp.Tick(60)
	}
	mid := sp.Value()
	if mid >= 1 {
		t.Fatalf("setup expected free particle still en route to 1, got value=%v", mid)
	}

	sp.SetTarget(2)
	if got := sp.Target(); got != 2 {
		t.Errorf("Target() after SetTarget(2) = %v, want 2", got)
	}

	for range 200 {
		sp.Tick(60)
	}
	if got := math.Abs(sp.Value() - 2); got > 0.005 {
		t.Errorf("after retarget to 2: |value - 2| = %v, want <= 0.005 (value=%v)",
			got, sp.Value())
	}
	if got := math.Abs(sp.Velocity()); got > 0.05 {
		t.Errorf("after retarget to 2: |velocity| = %v, want <= 0.05", got)
	}
}

// If this test fails, the package does not run a real damped-spring
// simulation: for example, the value is clamped, or a tween replaces the
// physics.
func TestUnderdampedOvershoots(t *testing.T) {
	sp := spring.New(0, 1, spring.Options{
		Stiffness: 20,
		Damping:   1, // zeta ≈ 0.11, deeply underdamped
		Mass:      1,
	})
	maxValue := math.Inf(-1)
	for range 200 {
		sp.Tick(60)
		if v := sp.Value(); v > maxValue {
			maxValue = v
		}
	}
	if maxValue <= 1 {
		t.Errorf("underdamped spring did not overshoot target=1; max value seen = %v", maxValue)
	}
}

func TestNewInitialState(t *testing.T) {
	sp := spring.New(7, 42, spring.Options{Stiffness: 1, Damping: 1, Mass: 1})
	if got := sp.Value(); got != 7 {
		t.Errorf("initial Value() = %v, want 7", got)
	}
	if got := sp.Velocity(); got != 0 {
		t.Errorf("initial Velocity() = %v, want 0", got)
	}
	if got := sp.Target(); got != 42 {
		t.Errorf("initial Target() = %v, want 42", got)
	}
}

// The result is -1 if Settled(tol) does not hold within limit frames.
func settleFrame(sp *spring.Spring, tol float64, limit int) int {
	for f := 1; f <= limit; f++ {
		sp.Tick(60)
		if sp.Settled(tol) {
			return f
		}
	}
	return -1
}

// The zero Options reaches Settled(0.005) at frame 68 with invDt=60. The
// simulation is deterministic, so the frame count is asserted exactly: a
// change here is a change to the default feel and should be deliberate.
func TestZeroOptionsSettleFrame(t *testing.T) {
	sp := spring.New(0, 1, spring.Options{})
	if got := settleFrame(sp, 0.005, 5000); got != 68 {
		t.Errorf("zero-Options spring settled at frame %d, want 68", got)
	}
}

func TestStiffnessOnlyMatchesZeroOptions(t *testing.T) {
	zero := spring.New(0, 1, spring.Options{})
	oneField := spring.New(0, 1, spring.Options{Stiffness: 80})
	explicit := spring.New(0, 1, spring.Options{
		Stiffness: 80, Damping: criticalDamping(80, 1), Mass: 1,
	})
	for n := range 200 {
		zero.Tick(60)
		oneField.Tick(60)
		explicit.Tick(60)
		if oneField.Value() != zero.Value() || oneField.Value() != explicit.Value() {
			t.Fatalf("frame %d: values diverge: zero=%v oneField=%v explicit=%v",
				n, zero.Value(), oneField.Value(), explicit.Value())
		}
		if oneField.Velocity() != zero.Velocity() || oneField.Velocity() != explicit.Velocity() {
			t.Fatalf("frame %d: velocities diverge: zero=%v oneField=%v explicit=%v",
				n, zero.Velocity(), oneField.Velocity(), explicit.Velocity())
		}
	}
	if got := settleFrame(spring.New(0, 1, spring.Options{Stiffness: 80}), 0.005, 5000); got != 68 {
		t.Errorf("Options{Stiffness: 80} settled at frame %d, want 68 (same as zero Options)", got)
	}
}

// Frame 39 is measured for 0→1 at invDt=60. The test asserts a bound so it
// pins "brisk and overshoot-free" rather than one k's exact trajectory.
func TestDerivedDampingIsCritical(t *testing.T) {
	sp := spring.New(0, 1, spring.Options{Stiffness: 300})
	maxValue := math.Inf(-1)
	settled := -1
	for f := 1; f <= 600; f++ {
		sp.Tick(60)
		if v := sp.Value(); v > maxValue {
			maxValue = v
		}
		if settled < 0 && sp.Settled(0.005) {
			settled = f
		}
	}
	if maxValue > 1 {
		t.Errorf("Stiffness-only spring overshot: max value %v > target 1 (damping did not derive critical)", maxValue)
	}
	if settled < 0 || settled > 60 {
		t.Errorf("Stiffness-only k=300 spring settled at frame %d, want within 60", settled)
	}
}
