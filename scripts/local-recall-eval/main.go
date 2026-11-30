// Evaluate lexical and EmbeddingGemma recall on synthetic saved memories.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/localmodel"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/retrieval"
)

var notes = []string{
	"The greenhouse humidity gauge is in the north shed, on the upper shelf.",
	"My bicycle needs a new inner tube. The rear wheel takes a 700×32 tire.",
	"The passport renewal appointment is Thursday at 09:10, at the Eastport consulate.",
	"Je préfère lire des réponses courtes quand je voyage.",
	"Le vétérinaire de Pixel s'appelle Dr Lambert.",
	"Refund approvals over 300 dollars go to the finance lead, Nora.",
	"The train reservation to Lakebridge is in folder Kestrel.",
	"Garden watering is scheduled for Tuesday and Saturday.",
	"The bike shop opens at 09:00 and stocks spare helmets.",
	"Nora handles travel reimbursement receipts on Fridays.",
}

var probes = []struct {
	query string
	index int
}{
	{"Where did I store the instrument for measuring moisture in the greenhouse?", 0},
	{"Which replacement part do I need for the flat bicycle tyre?", 1},
	{"When do I meet officials to renew my travel document?", 2},
	{"How concise should the assistant be while I'm on a trip?", 3},
	{"Who is the doctor who treats Pixel?", 4},
	{"Who signs off on expensive customer reimbursements?", 5},
	{"Where is the booking for the railway journey to Lakebridge?", 6},
	{"Quel est le programme pour arroser les plantes?", 7},
	{"What time does the helmet retailer start serving customers?", 8},
	{"Who reviews receipts for business trip expenses?", 9},
}

var unrelated = []string{
	"Explain singular value decomposition.",
	"What causes an eruption from Mount Etna?",
	"Write a regular expression for a hexadecimal RGB color.",
}

type score struct {
	Case        int   `json:"case"`
	LexicalRank int   `json:"lexical_rank"`
	VectorRank  int   `json:"vector_rank"`
	QueryMillis int64 `json:"query_ms"`
}

func evaluate(endpoint string) error {
	client, err := localmodel.NewClient(endpoint)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	models, err := client.Models(ctx)
	if err != nil {
		return err
	}
	var digest string
	for _, model := range models {
		if model.Name == localmodel.RecallTag {
			digest, err = localmodel.ModelDigest(model.Digest)
			if err != nil {
				return err
			}
		}
	}
	if digest == "" {
		return errors.New("install embeddinggemma:latest on the test runtime first")
	}
	root, err := os.MkdirTemp("", "hcb-recall-eval-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	store, err := memory.Open(root)
	if err != nil {
		return err
	}
	var documents []retrieval.Document
	for _, text := range notes {
		note, err := store.Add("fact", text, "", "synthetic recall evaluation", time.Time{})
		if err != nil {
			return err
		}
		documents = append(documents, retrieval.Document{ID: note.ID, Text: note.Text})
	}
	embedder := retrieval.Meter(retrieval.NewLocalEmbedder(client, digest), root)
	report := struct {
		Model       string  `json:"model"`
		Probes      []score `json:"probes"`
		LexicalAt1  int     `json:"lexical_at_1"`
		VectorAt1   int     `json:"vector_at_1"`
		LexicalAt3  int     `json:"lexical_at_3"`
		VectorAt3   int     `json:"vector_at_3"`
		ForgetWorks bool    `json:"forgotten_excluded"`
		Unrelated   int     `json:"unrelated_probes"`
		OffTopicHit int     `json:"unrelated_probes_with_vector_hits"`
	}{Model: embedder.ID()}
	for i, probe := range probes {
		target := documents[probe.index].ID
		expected := score{Case: i + 1}
		lexical, err := store.Search(probe.query, "", 3)
		if err != nil {
			return err
		}
		for rank, record := range lexical {
			if record.ID == target {
				expected.LexicalRank = rank + 1
			}
		}
		start := time.Now()
		lookup, stop := retrieval.Timeout(ctx)
		hits, err := retrieval.Search(lookup, root, "recall-eval", probe.query, documents, embedder, 3)
		stop()
		if err != nil {
			return fmt.Errorf("recall case %d: %w", i+1, err)
		}
		expected.QueryMillis = time.Since(start).Milliseconds()
		for rank, hit := range hits {
			if hit.ID == target {
				expected.VectorRank = rank + 1
			}
		}
		report.Probes = append(report.Probes, expected)
		if expected.LexicalRank > 0 {
			report.LexicalAt3++
		}
		if expected.VectorRank > 0 {
			report.VectorAt3++
		}
		if expected.LexicalRank == 1 {
			report.LexicalAt1++
		}
		if expected.VectorRank == 1 {
			report.VectorAt1++
		}
	}
	for _, query := range unrelated {
		hits, err := retrieval.Search(ctx, root, "recall-eval", query, documents, embedder, 3)
		if err != nil {
			return err
		}
		report.Unrelated++
		if len(hits) > 0 {
			report.OffTopicHit++
		}
	}
	if err := store.Forget(documents[0].ID); err != nil {
		return err
	}
	hits, err := retrieval.Search(ctx, root, "recall-eval", probes[0].query, documents, embedder, len(documents))
	if err != nil {
		return err
	}
	report.ForgetWorks = true
	for _, hit := range hits {
		report.ForgetWorks = report.ForgetWorks && hit.ID != documents[0].ID
	}
	output := json.NewEncoder(os.Stdout)
	output.SetIndent("", "  ")
	if err := output.Encode(report); err != nil {
		return err
	}
	if !report.ForgetWorks || report.OffTopicHit > 0 || report.VectorAt3 <= report.LexicalAt3 {
		return errors.New("recall acceptance criteria failed")
	}
	return nil
}

func main() {
	endpoint := flag.String("endpoint", "http://127.0.0.1:11434", "loopback Ollama endpoint")
	flag.Parse()
	if err := evaluate(*endpoint); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
