package main

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// rulePlaces is a file with most kinds of declaration and statement, one part
// of them a line.
const rulePlaces = `// Package p is for a test.
package p

import (
	"errors"

	"math/bits"
)

const A = 1

const (
	B = iota
	// C is next.
	C

	D = 5
)

var g int

var (
	h = 2
	l = []int{
		1,

		2,
	}
)

// T holds two.
type T struct {
	// X is first.
	X int

	Y, Z string
}

type (
	N int
	M map[string]int
)

type I interface {
	Get() int

	Set(n int)
}

// Get gives X.
func (t T) Get() int { return t.X }

func (t *T) Set(
	n int,
	s string,
) (
	r int,
	err error,
) {
	t.X = n

	t.Y = t.
		Z
	if n < 0 {
		return 0, errors.New(
			"negative",
		)
	} else if n == 0 {

		t.X = bits.Len(3)
	} else {
		// nothing
	}
	return n, nil
}

func loops(n int, xs []int) int {
	sum := 0
	for i := 0; i < n; i++ {
		if i == 3 {
			continue
		}

		sum += i
	}
	for _, x := range xs {
		sum += x
	}
	for sum > 100 {
		sum--
		break
	}
	for {
		return sum
	}
}

func choose(n int) (r int) {
	switch n {
	case 1:
		r = 1

	case 2,
		3:
		r = 2
	default:
	}
	switch {
	case n > 7:
		r = n +
			1
	}
	var (
		a = 1

		b int
	)
	const k = 4
	b = a
	b++
	b = k
	t := T{
		X: b,

		Y: "y",
	}
	t.Set(
		n,
		"s",
	)
	m := M{}
	m["a"] = 1
	delete(m, "a")
	p := &t
	p.X = 3
	if v, ok := m["a"]; ok {
		r = v
	}
	panic(
		"end",
	)
}

func last() {
	g = 1
}
`

var notCode = regexp.MustCompile(`(?m)//.*$`)

// TestNoRuleIsDropped: a rule on a line of its own, or behind code, is read or
// refused wherever it stands. Every rule says 7777, and is looked for. One run
// takes every fifth of 13,000 programs: each line, and each rule in each form.
func TestNoRuleIsDropped(t *testing.T) {
	lines := strings.Split(strings.TrimSuffix(rulePlaces, "\n"), "\n")
	type job struct {
		name, src string
	}
	if got, no := translateSrc(t, rulePlaces); len(no) > 0 || strings.Contains(got, "7777") {
		t.Fatalf("the file without a rule is refused: %v", no)
	}
	jobs := make(chan job)
	var mu sync.Mutex
	silent, read, refused := map[string][]int{}, 0, 0
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				got, no := translateSrc(t, j.src)
				mu.Lock()
				switch {
				case len(no) > 0:
					refused++
				case strings.Contains(notCode.ReplaceAllString(got, ""), "7777"):
					read++
				default:
					var line int
					name, at, _ := strings.Cut(j.name, "|")
					fmt.Sscan(at, &line)
					silent[name] = append(silent[name], line)
				}
				mu.Unlock()
			}
		}()
	}
	n, step := 0, 5
	if testing.Short() {
		step = 23
	}
	for _, rule := range []string{
		"requires 7777 == 7778", "ensures 7777 == 7778", "preserves 7777 == 7778", "invariant 7777 == 7778", "decreases 7777",
		"assert 7777 == 7778", "assume 7777 == 7778", "raw assert 7777 == 7778", "rule r: 7777 == 7778", "after assert 7777 == 7778",
		"&& 7777 == 7778", "|| (7777 == 7778)", "label L7777", "g7777 := 7777", "var v7777: Int := 7777", "if (7777 == 7778) { }",
	} {
		for _, how := range []string{"// @ %s\n", "//@ %s\n", "/*@ %s @*/\n", "/*@\n%s\n@*/\n", " // @ %s", " /*@ %s @*/"} {
			for i := range len(lines) + 1 {
				if n++; n%step != 0 {
					continue
				}
				put, src := fmt.Sprintf(how, rule), ""
				if strings.HasPrefix(how, " ") {
					if i == len(lines) || lines[i] == "" {
						continue
					}
					src = strings.Join(lines[:i+1], "\n") + put + "\n" + strings.Join(lines[i+1:], "\n") + "\n"
				} else {
					src = strings.Join(lines[:i], "\n") + "\n" + put + strings.Join(lines[i:], "\n") + "\n"
				}
				jobs <- job{fmt.Sprintf("%q|%d", fmt.Sprintf(how, rule), i+1), src}
			}
		}
	}
	close(jobs)
	wg.Wait()
	t.Logf("read %d, refused %d", read, refused)
	for name, at := range silent {
		t.Errorf("%s: dropped without a word at lines %v", name, at)
	}
}
