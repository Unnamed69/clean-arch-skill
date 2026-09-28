package usecases

type OkDTO struct {
	Value int
}

// Scan is a synchronous infinite-form loop with no wait — a greedy match/scan loop, legal under
// CA-17 whether or not it has its own break (rules.md CA-17 Tripwire: "a synchronous infinite-
// form loop with no wait ... is a parse loop and stays legal").
func (o *OkDTO) Scan(items []int, target int) int {
	i := 0
	for {
		if i >= len(items) {
			break
		}
		if items[i] == target {
			return i
		}
		i++
	}
	return -1
}
