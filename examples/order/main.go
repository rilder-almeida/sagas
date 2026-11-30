// Command order runs three orders through parallel steps that each produce their own output.
// The first order runs with no limit and completes. The second runs with the limit 1 and compensates its reservation.
// The third repeats the first order with the limit 1. Each run with the limit prints the order of its attempts.
package main

import "os"

func main() { os.Exit(execute(os.Stdout, os.Stderr)) }
