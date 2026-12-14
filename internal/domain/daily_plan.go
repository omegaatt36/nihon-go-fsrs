package domain

// DailyPlan sets the learner's daily new-item target, shared by every drill.
type DailyPlan struct {
	NewLimit int
	Timezone string
	// Introduced counts the new items reserved today.
	Introduced int
	// Saved is false while the learner still runs on the defaults.
	Saved bool
}
