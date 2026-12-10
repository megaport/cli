package utils

// Option configures a settings struct of type T.
// Callers define their own unexported settings struct and With... constructors.
type Option[T any] func(*T)

// ApplyOptions applies opts to target in order, so later options override earlier ones.
// Nil options are ignored, allowing callers to pass conditionally initialized options.
func ApplyOptions[T any](target *T, opts ...Option[T]) {
	for _, opt := range opts {
		if opt != nil {
			opt(target)
		}
	}
}
