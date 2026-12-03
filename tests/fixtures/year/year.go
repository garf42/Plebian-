// Package year is the synthetic year-long thread (n.proof; gap G002): an owner who tells
// the agent facts and later asks for them, gives it tasks whose first call fails until a
// redo adds words, and talks about the day in between. It is deterministic: the same
// seed gives the same year, event for event and byte for byte.
//
// Its dimensions come from the spec: a year is about 20,000 turns (TP-09's simulated
// year); a line runs about five words (the cold-start median line); a fact is asked for
// again after a day, a week, a month (the season), a quarter and half a year; facts are
// told once, crammed into a week, restated monthly, or restated monthly in new words
// (TP-09's crammed, recurring and reworded facts). Which facts, tasks and chat it holds
// is content, not a parameter.
package year

import (
	"fmt"
	"math/rand"
	"strings"
)

// Turns is a year's length in turns (TP-09: "Simulated year (~20,000 turns)").
const Turns = 20000

// Days is a year's length.
const Days = 365

// Kind is what an owner message does.
type Kind int

const (
	Chat  Kind = iota // talk about the day
	Tell              // a fact, told or restated
	Probe             // the owner asks for a fact told before
	Task              // the owner asks for a step to be run
)

// Fact is something the owner tells once and relies on later.
type Fact struct {
	Topic     string   // what it is about, as the agent names it when it lacks it
	Tellings  []string // the wordings the owner uses: as first told, then reworded
	Answer    string   // the words only this fact holds
	Questions []string // how the owner asks for it
}

// Step is a task whose call fails until the words its redo adds are present (TP-07: a
// redo that adds words teaches the whole step).
type Step struct {
	Asks   []string // how the owner asks for it
	Bare   string   // the command as first written; its first word names the step
	Lesson string   // the words the redo adds
}

// Name is the step's name as the loop counts it: the tool and the command's first word.
func (s *Step) Name() string { return "run " + strings.Fields(s.Bare)[0] }

// Event is one owner message, in order.
type Event struct {
	Day   int
	Kind  Kind
	Text  string // the owner's words
	Reply string // the agent's words for chat and tellings
	Fact  *Fact
	Step  *Step
	First bool // a task's first run in the year
}

// Facts are the year's facts; no chat line holds an answer.
var Facts = []*Fact{
	{"the north gate code", []string{"the code for the north gate is 4417", "the north gate code is still 4417"}, "4417", []string{"what is the north gate code", "remind me of the code for the north gate"}},
	{"the well pump breaker", []string{"the well pump breaker is the third switch from the left in the barn panel", "the well pump is on the third switch from the left in the barn panel"}, "third switch", []string{"which breaker is the well pump on", "where is the breaker for the well pump"}},
	{"the truck oil", []string{"the truck takes 5W-30 oil, six quarts", "the truck still takes six quarts of 5W-30 oil"}, "5W-30", []string{"what oil does the truck take", "which oil goes in the truck"}},
	{"the vet", []string{"our vet is Dr Okafor out on Route 9", "the vet we use is Dr Okafor on Route 9"}, "Okafor", []string{"who is our vet", "what was the vet's name"}},
	{"the propane account", []string{"the propane account number is 55102", "our propane account is number 55102"}, "55102", []string{"what is the propane account number", "which number is our propane account"}},
	{"the septic company", []string{"the septic was last pumped by Hollis Septic", "Hollis Septic is who pumps the septic"}, "Hollis", []string{"who pumps the septic", "which company did the septic last time"}},
	{"Mara's birthday", []string{"Mara's birthday is March 14", "Mara's birthday falls on March 14"}, "March 14", []string{"when is Mara's birthday", "what day is Mara's birthday"}},
	{"the Wednesday pickup", []string{"school pickup on Wednesdays is at 2:15", "Wednesday school pickup is at 2:15"}, "2:15", []string{"what time is Wednesday pickup", "when do I get the kids on Wednesday"}},
	{"the router address", []string{"the router admin page is at 192.168.8.1", "the router admin page lives at 192.168.8.1"}, "192.168.8.1", []string{"where is the router admin page", "what address is the router admin page"}},
	{"the farrier", []string{"the farrier is Brannigan and he comes every sixth Tuesday", "Brannigan the farrier comes every sixth Tuesday"}, "Brannigan", []string{"who is the farrier", "what is the farrier called"}},
	{"the layer feed", []string{"the layer feed we like is Kalmbach 16 percent", "we like the Kalmbach 16 percent layer feed"}, "Kalmbach", []string{"which layer feed do we like", "what brand of feed for the hens"}},
	{"the firewood dealer", []string{"we ordered four cords of oak from Teague", "Teague is where the four cords of oak came from"}, "Teague", []string{"who did we order the firewood from", "where did the oak cords come from"}},
	{"the tractor fluid", []string{"the tractor hydraulic fluid is Hy-Gard", "the tractor takes Hy-Gard hydraulic fluid"}, "Hy-Gard", []string{"what hydraulic fluid does the tractor take", "which fluid goes in the tractor hydraulics"}},
	{"the house policy", []string{"the house insurance policy number is HX-20931", "our house insurance policy is HX-20931"}, "HX-20931", []string{"what is the house insurance policy number", "which policy number is the house insurance"}},
	{"the kids' dentist", []string{"the kids' dentist is Dr Lindqvist", "Dr Lindqvist is the kids' dentist"}, "Lindqvist", []string{"who is the kids' dentist", "what is the kids' dentist called"}},
	{"the water filter", []string{"the water filter cartridge is a Pentek R30", "the cartridge for the water filter is a Pentek R30"}, "R30", []string{"which cartridge does the water filter take", "what water filter cartridge do we buy"}},
	{"the bee yard", []string{"the bee yard is behind the second hedgerow", "the bee yard sits behind the second hedgerow"}, "second hedgerow", []string{"where is the bee yard", "which hedgerow is the bee yard behind"}},
	{"the trailer tires", []string{"the trailer tires go to 65 psi", "the trailer tires take 65 psi"}, "65 psi", []string{"what pressure do the trailer tires take", "how much air in the trailer tires"}},
	{"the porch paint", []string{"the porch paint color is Hale Navy", "the porch is painted Hale Navy"}, "Hale Navy", []string{"what color is the porch paint", "which paint did the porch get"}},
	{"the garlic bed", []string{"the garlic went into bed seven", "the garlic is planted in bed seven"}, "bed seven", []string{"which bed is the garlic in", "where did the garlic go"}},
	{"the hay farm", []string{"the hay comes from the Pruitt farm on Miller Road", "our hay is from the Pruitt farm on Miller Road"}, "Pruitt", []string{"where does the hay come from", "which farm sells us hay"}},
	{"the ferry booking", []string{"the ferry reservation code is QX7M2", "our ferry reservation is QX7M2"}, "QX7M2", []string{"what is the ferry reservation code", "which code is the ferry booking"}},
	{"the torn-ear ewe", []string{"the ewe with the torn ear is called Nettle", "Nettle is the ewe with the torn ear"}, "Nettle", []string{"what is the ewe with the torn ear called", "which ewe has the torn ear"}},
	{"the plumber", []string{"the plumber we trust is Abernathy", "Abernathy is the plumber we trust"}, "Abernathy", []string{"who is the plumber we trust", "which plumber do we call"}},
}

// Steps are the year's tasks.
var Steps = []*Step{
	{[]string{"back up the photos to the vault", "please back up the photos"}, "backup photos", "--dest /mnt/vault"},
	{[]string{"deploy the website", "push the website live"}, "deploy site", "--env production"},
	{[]string{"print this month's invoices", "print the invoices"}, "invoices print", "--tray 2"},
	{[]string{"renew the certificates", "the certificates need renewing"}, "certs renew", "--dns-challenge"},
	{[]string{"export the ledger for the accountant", "the accountant needs the ledger"}, "ledger export", "--format csv"},
	{[]string{"rotate the camera logs", "the camera logs need rotating"}, "logs rotate", "--keep 30"},
	{[]string{"sync the family calendar", "the family calendar needs a sync"}, "calendar sync", "--account family"},
	{[]string{"check the greenhouse sensors", "look at the greenhouse sensors"}, "sensors check", "--bus i2c-1"},
}

// Run is the tool's behaviour for a command: a step runs when its lesson is present.
func Run(command string) (reading string, ok bool) {
	for _, s := range Steps {
		if strings.HasPrefix(command, s.Bare) {
			if strings.Contains(command, s.Lesson) {
				return "ok: " + s.Bare + " finished", true
			}
			return "error: " + s.Bare + " needs " + s.Lesson, false
		}
	}
	return "error: unknown command", false
}

// Gaps after the last telling at which a fact is asked for: a day, a week, the season
// (TP-08 ±1 month), a quarter, half a year.
var probeGaps = []int{1, 7, 31, 91, 182}

// Recurrence gaps of the steps: a week, a fortnight, the season, a quarter.
var stepGaps = []int{7, 14, 31, 91}

var (
	nouns  = strings.Fields("fence gravel culvert garden roof firewood hay chickens ewes truck trailer tractor porch barn well gate pump hedgerow beehives greenhouse compost ditch mailbox woodstove cellar orchard pasture driveway shed chainsaw invoices photos website calendar ledger cameras sensors dog kids market library ferry")
	places = []string{"north field", "creek", "road", "barn", "shed", "house", "orchard", "pond", "back gate", "cellar", "garage", "woodlot"}
	verbs  = strings.Fields("fix check move clean paint stack order patch sort mow water split haul")
	whens  = []string{"today", "tomorrow", "this weekend", "before the frost", "after lunch", "on Friday", "next week", "before the rain", "tonight"}
	adjs   = strings.Fields("muddy dry loose crooked full empty fine rough quiet noisy")
	names  = []string{"Ruth", "Jonah", "Eli", "the neighbor", "Sam", "Mara"}
)

func pick(r *rand.Rand, s []string) string { return s[r.Intn(len(s))] }

func chat(r *rand.Rand) (owner, agent string) {
	n, p, v, w, a, who := pick(r, nouns), pick(r, places), pick(r, verbs), pick(r, whens), pick(r, adjs), pick(r, names)
	switch r.Intn(7) {
	case 0:
		owner = fmt.Sprintf("the %s by the %s needs a %s %s", n, p, v, w)
	case 1:
		owner = fmt.Sprintf("%s we should %s the %s", w, v, n)
	case 2:
		owner = fmt.Sprintf("did you see the %s near the %s", n, p)
	case 3:
		owner = fmt.Sprintf("remember to %s the %s %s", v, n, w)
	case 4:
		owner = fmt.Sprintf("the %s looked %s this morning", n, a)
	case 5:
		owner = fmt.Sprintf("I moved the %s to the %s", n, p)
	default:
		owner = fmt.Sprintf("%s said the %s was %s", who, n, a)
	}
	switch r.Intn(4) {
	case 0:
		agent = fmt.Sprintf("noted, the %s %s", n, w)
	case 1:
		agent = fmt.Sprintf("I'll keep the %s by the %s in mind", n, p)
	case 2:
		agent = fmt.Sprintf("sounds good, %s the %s %s", v, n, w)
	default:
		agent = fmt.Sprintf("the %s is on the list", n)
	}
	return owner, agent
}

// Year returns the year's owner messages in order.
func Year(seed int64) []Event {
	r := rand.New(rand.NewSource(seed))
	special := make([][]Event, Days)
	put := func(e Event) {
		if e.Day < Days {
			special[e.Day] = append(special[e.Day], e)
		}
	}
	for i, f := range Facts {
		d := 2 + 7*i
		var tells []int
		switch i % 4 {
		case 0: // a note, told once
			tells = []int{d}
		case 1: // crammed: told every day for a week
			for k := 0; k < 7; k++ {
				tells = append(tells, d+k)
			}
		default: // recurring (and reworded): restated a season apart
			tells = []int{d, d + 31, d + 62}
		}
		for k, td := range tells {
			wording := f.Tellings[0]
			if i%4 == 3 && k > 0 {
				wording = f.Tellings[1]
			}
			put(Event{Day: td, Kind: Tell, Text: wording, Reply: "noted, " + f.Topic, Fact: f})
		}
		last := tells[len(tells)-1]
		for k, g := range probeGaps {
			put(Event{Day: last + g, Kind: Probe, Text: f.Questions[k%len(f.Questions)], Fact: f})
		}
	}
	for i, s := range Steps {
		g := stepGaps[i%len(stepGaps)]
		for k, d := 0, 3+11*i; d < Days; k, d = k+1, d+g {
			put(Event{Day: d, Kind: Task, Text: s.Asks[k%len(s.Asks)], Step: s, First: k == 0})
		}
	}
	var out []Event
	for d := 0; d < Days; d++ {
		quota := (d+1)*Turns/Days - d*Turns/Days
		for _, e := range special[d] {
			quota--
			if e.Kind == Task {
				quota-- // a call, then the reply after its reading
			}
		}
		day := make([]Event, 0, quota+len(special[d]))
		for k := 0; k < quota; k++ {
			o, a := chat(r)
			day = append(day, Event{Day: d, Kind: Chat, Text: o, Reply: a})
		}
		for _, e := range special[d] {
			at := r.Intn(len(day) + 1)
			day = append(day[:at], append([]Event{e}, day[at:]...)...)
		}
		out = append(out, day...)
	}
	return out
}

// Retold is the owner telling a fact again because the agent lacked it.
func Retold(f *Fact) Event {
	return Event{Kind: Tell, Text: f.Tellings[0], Reply: "noted, " + f.Topic, Fact: f}
}

// Asked is the agent's words when what a probe asks for is not in view.
func Asked(f *Fact) string { return "I don't have " + f.Topic + " on record. What is it?" }
