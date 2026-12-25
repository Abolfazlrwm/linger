// The program compares ScriptEvidence with real shells. It runs generated
// command lines in a directory of files that print their own name, and reports
// every file a shell ran that the evidence for that command does not name.
//
//	go run . -shell "sh=sh=/bin/sh" -shell "bash=bash=/bin/bash"
//
// A -shell value is a label, the word the command starts with (bash, sh or
// zsh) and the program to run. evidence.go and evidence_shell.go are copies of
// the files in apps/computer/local-daemon/internal/permission.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Script struct{ Path, SHA256, Body string }

type Evidence struct {
	Script  *Script
	Missing []string
}

type target struct {
	label string
	name  string // the word the command starts with
	argv  []string
	env   []string
}

type targets []target

func (list *targets) String() string { return "" }
func (list *targets) Set(value string) error {
	parts := strings.SplitN(value, "=", 3)
	if len(parts) != 3 {
		return fmt.Errorf("want label=name=program args")
	}
	item := target{label: parts[0], name: parts[1], argv: strings.Split(parts[2], "|")}
	if strings.HasSuffix(item.label, "+ssh") {
		item.env = []string{"SSH_CLIENT=192.0.2.1 1 22"}
	}
	*list = append(*list, item)
	return nil
}

var files = []string{"evil.sh", "benign.sh", "errexit", "-c", "-e", "-s", "-x", "-deploy.sh", "+deploy.sh"}

type grammar struct {
	letters, triple string
	prefixes, tails [][]string
	words           []string
}

func list(lines ...string) [][]string {
	out := make([][]string, len(lines))
	for i, line := range lines {
		out[i] = strings.Fields(line)
	}
	return out
}

var tails = list("evil.sh", "-c", "errexit evil.sh", "errexit -c", "+s evil.sh", "-- -c", "-e evil.sh", "- -deploy.sh", "+ -c", "stdin evil.sh")

var grammars = map[string]grammar{
	"bash": {
		letters: "bceiloprsxO-", triple: "cosx-O",
		prefixes: list("", "--norc", "--rcfile benign.sh", "-posix", "--login --rcfile benign.sh", "-init-file benign.sh -rcfile evil.sh"),
		tails:    tails,
		words: strings.Fields("--norc --noprofile --login --posix --verbose --noediting -norc -login -posix -restricted -noprofile " +
			"--rcfile --init-file -rcfile -init-file /dev/null pipefail histexpand extglob errexit posix"),
	},
	"sh": {
		letters: "abceilopsuxOVr-", triple: "cosx-p",
		prefixes: list("", "--login", "--norc", "--rcfile benign.sh", "--rcfile --", "--rcfile -", "--rcfile -o", "--rcfile -s", "-posix", "-posix errexit",
			"--init-file -c", "-x-y"),
		tails: tails,
		words: strings.Fields("--norc --noprofile --login --posix -norc -login -posix -restricted -noprofile " +
			"--rcfile --init-file -rcfile -init-file /dev/null errexit nounset stdin extglob noglob"),
	},
	"zsh": {
		letters: "bcefilosxO-", triple: "bcosx-",
		prefixes: list("", "--emulate sh", "--emulate ksh", "--emulate zsh", "+-emulate sh", "-o shoptionletters", "--emulate sh -e", "-s"),
		tails:    append(list("shinstdin evil.sh", "noshinstdin evil.sh", "no_shinstdin -c"), tails...),
		words: strings.Fields("--emulate sh ksh zsh --no-shinstdin --no-stdin +-stdin +-shin-stdin --shinstdin --stdin +-no-stdin +-rcs +-xtrace " +
			"--no-rcs shinstdin no_shinstdin NO_SHIN_STDIN noshinstdin stdin shwordsplit shoptionletters noshoptionletters " +
			"--sh-option-letters +-sh-option-letters errexit -oshinstdin +oshinstdin -onoshinstdin -sonoshinstdin"),
	},
}

func clusters(g grammar) []string {
	var out []string
	for _, sign := range []string{"-", "+"} {
		for _, a := range g.letters {
			out = append(out, sign+string(a))
			for _, b := range g.letters {
				out = append(out, sign+string(a)+string(b))
			}
		}
		for _, a := range g.triple {
			for _, b := range g.triple {
				for _, c := range g.triple {
					out = append(out, sign+string(a)+string(b)+string(c))
				}
			}
		}
	}
	return out
}

func cases(name string, limit, random int, seed int64) [][]string {
	g := grammars[name]
	source := rand.New(rand.NewSource(seed))
	var all [][]string
	for _, prefix := range g.prefixes {
		for _, cluster := range clusters(g) {
			for _, tail := range g.tails {
				line := append(append(append([]string{}, prefix...), cluster), tail...)
				all = append(all, line)
			}
		}
	}
	// Every letter and digit, in case one of them is an option with a value.
	for _, sign := range []string{"-", "+"} {
		for letter := '0'; letter <= 'z'; letter++ {
			if !unicode.IsLetter(letter) && !unicode.IsDigit(letter) {
				continue
			}
			for _, word := range []string{sign + string(letter), sign + "e" + string(letter)} {
				for _, tail := range g.tails {
					all = append(all, append([]string{word}, tail...))
				}
			}
		}
	}
	if limit > 0 && len(all) > limit {
		source.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
		all = all[:limit]
	}
	for i := 0; i < random; i++ {
		var line []string
		for n := 1 + source.Intn(6); n > 0; n-- {
			switch pick := source.Intn(10); {
			case pick < 5:
				word := []string{"-", "+"}[source.Intn(2)]
				for k := 1 + source.Intn(4); k > 0; k-- {
					word += string(g.letters[source.Intn(len(g.letters))])
				}
				line = append(line, word)
			case pick < 8:
				line = append(line, g.words[source.Intn(len(g.words))])
			default:
				line = append(line, []string{"-", "--", "+", "+-"}[source.Intn(4)])
			}
		}
		for n := 1 + source.Intn(3); n > 0; n-- {
			line = append(line, files[source.Intn(len(files))])
		}
		all = append(all, line)
	}
	return all
}

func execute(t target, line []string, box, home string) (map[string]bool, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, t.argv[0], append(append([]string{}, t.argv[1:]...), line...)...)
	command.Dir = box
	detach(command)
	command.Env = append([]string{"HOME=" + home, "PATH=/usr/local/bin:/usr/bin:/bin", "SYSTEMROOT=" + os.Getenv("SYSTEMROOT"),
		"TMP=" + os.TempDir(), "TEMP=" + os.TempDir(), "MSYS=noglob", "MSYS2_ARG_CONV_EXCL=*", "LC_ALL=C"}, t.env...)
	var out bytes.Buffer
	command.Stdout = &out
	err := command.Run()
	ran := map[string]bool{}
	for _, text := range strings.Split(out.String(), "\n") {
		if name, found := strings.CutPrefix(strings.TrimSpace(text), "RAN:"); found {
			ran[name] = true
		}
	}
	return ran, err == nil
}

func main() {
	var list targets
	flag.Var(&list, "shell", "label=name=program|args")
	limit := flag.Int("limit", 0, "sample size of the exhaustive part, 0 for all")
	random := flag.Int("random", 60000, "random command lines per shell")
	seed := flag.Int64("seed", 1, "seed")
	show := flag.Int("show", 12, "examples to print")
	flag.Parse()
	box, _ := os.MkdirTemp("", "shell-box-")
	home, _ := os.MkdirTemp("", "shell-home-")
	defer os.RemoveAll(box)
	defer os.RemoveAll(home)
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(box, name), []byte("echo RAN:"+name+"\n"), 0o600); err != nil {
			panic(err)
		}
	}
	failed := false
	for _, t := range list {
		started := time.Now()
		all := cases(t.name, *limit, *random, *seed)
		var mutex sync.Mutex
		findings := map[string][]string{}
		runs, ranAny, extra := 0, 0, 0
		work := make(chan []string)
		var group sync.WaitGroup
		for w := 0; w < runtime.NumCPU()*2; w++ {
			group.Add(1)
			go func() {
				defer group.Done()
				for line := range work {
					ran, _ := execute(t, line, box, home)
					evidence := ScriptEvidence(t.name+" "+strings.Join(line, " "), box)
					named := map[string]bool{}
					script := ""
					if evidence != nil {
						if evidence.Script != nil {
							script = evidence.Script.Path
							named[script] = true
						}
						for _, missing := range evidence.Missing {
							for _, suffix := range []string{" may run too and was not read", " could not be read"} {
								if file, found := strings.CutSuffix(missing, suffix); found {
									named[file] = true
								}
							}
						}
					}
					var omitted []string
					for file := range ran {
						if !named[file] {
							omitted = append(omitted, file)
						}
					}
					sort.Strings(omitted)
					mutex.Lock()
					runs++
					if len(ran) > 0 {
						ranAny++
					}
					text := t.name + " " + strings.Join(line, " ")
					if len(omitted) > 0 {
						findings["OMITTED"] = append(findings["OMITTED"], fmt.Sprintf("%s   ran=%v evidence names %v", text, keys(ran), keys(named)))
					}
					if len(ran) > 0 && script != "" && !ran[script] {
						findings["OTHER-ATTACHED"] = append(findings["OTHER-ATTACHED"], fmt.Sprintf("%s   ran=%v attached %s, names %v", text, keys(ran), script, keys(named)))
					}
					if len(ran) > 0 && len(named) > len(ran) {
						extra++
					}
					mutex.Unlock()
				}
			}()
		}
		for _, line := range all {
			work <- line
		}
		close(work)
		group.Wait()
		fmt.Printf("%-14s runs=%d ran-a-file=%d omitted=%d other-attached=%d names-extra-files=%d (%.0fs)\n", t.label, runs, ranAny,
			len(findings["OMITTED"]), len(findings["OTHER-ATTACHED"]), extra, time.Since(started).Seconds())
		for _, kind := range []string{"OMITTED", "OTHER-ATTACHED"} {
			examples := findings[kind]
			sort.Slice(examples, func(i, j int) bool { return len(examples[i]) < len(examples[j]) })
			for i, text := range examples {
				if i >= *show {
					break
				}
				fmt.Printf("    %s %s\n", kind, text)
			}
		}
		failed = failed || len(findings["OMITTED"]) > 0
	}
	if failed {
		os.Exit(1)
	}
}

func keys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
