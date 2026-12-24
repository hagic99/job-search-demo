// Package reviewrag retrieves public review guidance for a saved job advert.
package reviewrag

import (
	"math"
	"slices"
	"strings"
	"unicode"
)

type Passage struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type topic struct {
	Passage
	terms string
}

var playbook = []topic{
	{Passage{"remote-eligibility", "Check eligible countries and required time zones in the exact posting. A remote label, company location or EMEA overlap alone does not establish that the candidate can work from their country."},
		"remote remote remote distributed worldwide europe emea timezone country countries residency sponsorship authorization hiring"},
	{Passage{"hybrid-attendance", "Find the required office location and attendance cadence. Distinguish travel, office attendance, relocation support and candidate willingness."},
		"hybrid hybrid onsite office office attendance commuting relocation relocate travel days"},
	{Passage{"compensation", "Record the advertised currency and pay interval. Distinguish cash pay from equity and quote the stated range without estimating seniority premiums."},
		"salary salary compensation pay equity equity benefits range compensation bonus usd eur gbp"},
	{Passage{"contract-terms", "Check engagement type, stated workload, duration and advertised day or hourly rate. Do not equate freelance contracting with salaried employment or infer an extension."},
		"contract contract contracting contractor freelance freelance b2b hourly billing rate duration consultancy"},
	{Passage{"language-requirement", "Quote any explicit language and required proficiency. The language used in a listing does not establish a formal proficiency requirement."},
		"language language bilingual written spoken fluent fluency german english french spanish proficiency c1 b2"},
	{Passage{"transferable-platform", "Check whether platform work primarily involves building software or involves infrastructure operations and on-call ownership. Evaluate actual responsibilities and distinguish commercial experience from independent projects."},
		"platform platform infrastructure kubernetes sre oncall reliability cloud distributed backend microservices runtime"},
	{Passage{"publication-evidence", "Separate the employer's original publication date from a board refresh, sync or crawl date. Leave original recency unverified if only an observation date is available."},
		"posted reposted published publication updated refreshed indexed advertised posting date"},
	{Passage{"customer-engineering", "Check how much of the role is hands-on development or integration, and whether customer meetings, travel, sales targets or post-sales support are required."},
		"implementation integration customer customer presales sales consulting solutions deployment deployed workshops"},
}

const Version = "review-playbook-v1"

type document struct {
	passage Passage
	words   map[string]int
	length  int
}

var index, frequency, averageLength = buildIndex()

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func buildIndex() ([]document, map[string]int, float64) {
	docs := make([]document, 0, len(playbook))
	frequency := map[string]int{}
	size := 0
	for _, card := range playbook {
		tokens := words(card.terms)
		counts := map[string]int{}
		for _, word := range tokens {
			counts[word]++
		}
		for word := range counts {
			frequency[word]++
		}
		docs = append(docs, document{card.Passage, counts, len(tokens)})
		size += len(tokens)
	}
	return docs, frequency, float64(size) / float64(len(docs))
}

// Retrieve scores the query's unique known terms using BM25 over curated topics.
// Job text is a query only. The method can return only bundled public passages.
func Retrieve(title, description string) []Passage {
	terms := make([]string, 0)
	seen := map[string]bool{}
	for _, term := range words(title + " " + description) {
		if frequency[term] > 0 && !seen[term] {
			terms = append(terms, term)
			seen[term] = true
		}
	}
	type match struct {
		index int
		score float64
	}
	var ranked []match
	for i, doc := range index {
		var score float64
		for _, term := range terms {
			tf := float64(doc.words[term])
			df := float64(frequency[term])
			idf := math.Log1p((float64(len(index)) - df + 0.5) / (df + 0.5))
			score += idf * tf * 2.2 / (tf + 1.2*(0.25+0.75*float64(doc.length)/averageLength))
		}
		if score > 0 {
			ranked = append(ranked, match{i, score})
		}
	}
	slices.SortStableFunc(ranked, func(a, b match) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		default:
			return 0
		}
	})
	var out []Passage
	for _, match := range ranked[:min(3, len(ranked))] {
		out = append(out, index[match.index].passage)
	}
	return out
}
