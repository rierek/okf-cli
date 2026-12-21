package tagwrite

import (
	"fmt"
	"strings"

	"github.com/rierek/okf-cli/go/internal/catalogue"
	"github.com/rierek/okf-cli/go/internal/cli"
	"github.com/rierek/okf-cli/go/internal/complete"
	"github.com/rierek/okf-cli/go/internal/diffs"
	"github.com/rierek/okf-cli/go/internal/envelope"
	"github.com/rierek/okf-cli/go/internal/frontmatter"
	"github.com/rierek/okf-cli/go/internal/linkscan"
	"github.com/rierek/okf-cli/go/internal/okferr"
	"github.com/rierek/okf-cli/go/internal/okflink"
	"github.com/rierek/okf-cli/go/internal/pyjson"
	"github.com/rierek/okf-cli/go/internal/textout"
	"github.com/rierek/okf-cli/go/internal/wikisync"
)

const syncScopeHelp = "<bundle> or <bundle>/<subdir> (default: whole catalogue)"

// registerSync attaches `sync-insert` and `sync-update` with their completers (Python
// add_sync_insert_parser and add_sync_update_parser).
func registerSync(app *cli.App) {
	app.Attach("sync-insert", cli.Spec{
		Args: []cli.Arg{
			{Dest: "consumer", Help: "consumer concept to insert into (<bundle>/<concept-id>)"},
			{Dest: "concept", Help: "canonical owner concept (<bundle>/<concept-id>)"},
			{Dest: "block_id", Metavar: []string{"block-id"}, Help: "canon block id to materialise"},
			{Flags: []string{"--apply"}, Action: cli.StoreTrue, Help: "write the block (default: dry-run preview only)"},
			cli.JSON(),
		},
		Handler: runSyncInsert,
	})
	complete.Attach([]string{"sync-insert"}, "consumer", complete.Concepts)
	complete.Attach([]string{"sync-insert"}, "concept", complete.Concepts)
	complete.Attach([]string{"sync-insert"}, "block_id", wikisync.CompleteBlockIDs)

	app.Attach("sync-update", cli.Spec{
		Args: []cli.Arg{
			{Dest: "target", Nargs: cli.Optional, Help: syncScopeHelp},
			{Flags: []string{"--source"}, Help: "only blocks whose canonical source is this path (/bundle/concept.md)"},
			{Flags: []string{"--block"}, Metavar: []string{"BLOCK_ID"}, Help: "only blocks with this id"},
			{Flags: []string{"--apply"}, Action: cli.StoreTrue, Help: "write changes (default: dry-run preview only)"},
			{Flags: []string{"--force"}, Action: cli.StoreTrue,
				Help: "also overwrite a consumer copy that was modified locally (discards it)"},
			cli.JSON(),
		},
		Handler: runSyncUpdate,
	})
	complete.Attach([]string{"sync-update"}, "target", complete.Scopes)
	complete.Attach([]string{"sync-update"}, "source", wikisync.CompleteCanonSources)
	complete.Attach([]string{"sync-update"}, "block", wikisync.CompleteCanonBlockIDs)
}

// renderSyncBlock is Python render_sync_block, the one place the sync notation is authored. The
// visible callout sits between the opening marker and the body marker, so the hash covers the
// payload alone. hash is the fingerprint of the owner's payload (wikisync.PayloadHash); payload is
// the text written, rebased for the consumer.
func renderSyncBlock(blockID, source, payload, hash string) string {
	return catalogue.SyncOpenLit + "id=" + blockID + " source=" + source + " hash=" + hash + " -->\n" +
		"> [!quote] Synchronisiert aus `" + source + "` — Canon-Owner, hier nicht bearbeiten.\n" +
		catalogue.SyncBody + "\n" + strings.Trim(payload, "\n") + "\n" + catalogue.SyncEnd
}

// unreadableReason is the reason on the row of a block whose canon payload the consumer scan would
// not read back.
const unreadableReason = "the canon payload does not read back as one block (a code fence that never closes, or a marker line in it) — fix it in the owner first"

// renderChecked is renderSyncBlock for the canon payload of an owner, rebased for the consumer. It
// is the write guard: the block is parsed the way the next scan will parse it and only returned
// when that reads exactly one well-formed block with the same id, source and payload. A payload
// that would end the block early, open a second block or leave a fence open fails here.
func renderChecked(layout *okflink.Layout, blockID, source, payload, ownerAbs, consumerAbs string) (string, bool) {
	rebased := linkscan.Rebase(layout, payload, ownerAbs, consumerAbs)
	block := renderSyncBlock(blockID, source, rebased, wikisync.PayloadHash(layout, ownerAbs, payload))
	got := wikisync.ParseSyncBlocks(block)
	ok := len(got) == 1 && !got[0].Malformed && got[0].ID == blockID && got[0].Source == source &&
		got[0].Payload == "\n"+strings.Trim(rebased, "\n")+"\n"
	return block, ok
}

// syncOrQuestion is Python `s or "?"`: the part of a block address a malformed marker lacks.
func syncOrQuestion(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

// syncAddr is Python _sync_addr: `/bundle/owner.md#block-id`, still printable for a malformed marker.
func syncAddr(b wikisync.SyncBlock) string {
	return syncOrQuestion(b.Source) + "#" + syncOrQuestion(b.ID)
}

// syncRow is Python _block_row, plus the status of an unresolvable block. A marker that did not
// parse has neither source nor id (null).
func syncRow(h wikisync.SyncHit, withStatus bool) pyjson.Obj {
	var source, id any
	if h.Block.MarkerParsed {
		source, id = h.Block.Source, h.Block.ID
	}
	row := pyjson.O("consumer", h.Rel, "source", source, "id", id)
	if withStatus {
		row.Set("status", h.Status)
	}
	return row
}

func syncRows(hits []wikisync.SyncHit, withStatus bool) []pyjson.Obj {
	rows := make([]pyjson.Obj, len(hits))
	for i, h := range hits {
		rows[i] = syncRow(h, withStatus)
	}
	return rows
}

// unresolvableRows is the rows of the blocks sync-update never writes: the status and, where the
// status does not say why, the reason.
func unresolvableRows(hits []wikisync.SyncHit, reasons map[syncKey]string) []pyjson.Obj {
	rows := syncRows(hits, true)
	for i, h := range hits {
		if r := reasons[syncKey{h.Path, h.Block.Start}]; r != "" {
			rows[i].Set("reason", r)
		}
	}
	return rows
}

// readsBack reports whether the canon payload of a hit renders to a block the scan reads back.
func readsBack(layout *okflink.Layout, h wikisync.SyncHit, canon wikisync.CanonIndex) bool {
	rel := strings.TrimLeft(h.Block.Source, "/")
	_, ok := renderChecked(layout, h.Block.ID, h.Block.Source, canon[wikisync.CanonKey{Rel: rel, ID: h.Block.ID}],
		catalogue.Join(layout.Root(), rel), h.Path)
	return ok
}

// syncFilter is the value of an option as a pointer: nil when the option is absent, so an empty
// value still filters (Python `is not None`).
func syncFilter(a *cli.Args, dest string) *string {
	if !a.Has(dest) {
		return nil
	}
	s := a.String(dest)
	return &s
}

// syncVerbWidth is the width of the verb column of a sync row: `would reformat` fits.
const syncVerbWidth = 15

// syncVerb is the verb column of a sync row: `would <do>` with `would` painted in a preview, <done>
// once applied.
func syncVerb(apply bool, do, done string) string {
	paint := textout.Stdout()
	if apply {
		return textout.Pad(paint(done), syncVerbWidth)
	}
	return textout.Pad(paint("would")+" "+do, syncVerbWidth)
}

// runSyncInsert is Python cmd_sync_insert: append the canon block `block-id` of the owner to the
// consumer. The frontmatter is not touched; the text is cut at it only to find the body.
func runSyncInsert(root string, a *cli.Args) (any, error) {
	blockID, apply := a.String("block_id"), a.Bool("apply")
	ownerPath, ownerRel, payload, err := wikisync.CanonPayload(root, a.String("concept"), blockID)
	if err != nil {
		return nil, err
	}
	source := "/" + ownerRel
	consumerPath, err := catalogue.ResolveConcept(root, a.String("consumer"))
	if err != nil {
		return nil, err
	}
	consumerRel := relPath(root, consumerPath)
	layout, err := okflink.Open(root)
	if err != nil {
		return nil, err
	}
	if err := layout.RefuseWrite(consumerPath); err != nil {
		return nil, err
	}
	if consumerPath == ownerPath {
		return nil, okferr.Newf(okferr.InvalidInput, "%s owns `%s` — a canon owner does not consume its own block",
			consumerRel, blockID)
	}
	stored, ok, err := catalogue.ReadFileVerbatim(consumerPath)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, okferr.Newf(okferr.NonConformant, "not valid UTF-8: %s", consumerRel)
	}
	doc := frontmatter.Read(stored)
	// A fence left open swallows everything after it: the appended block would be code, and the
	// duplicate guard below could not see it on a second insert.
	if line := catalogue.UnclosedFence(doc.Body); line > 0 {
		return nil, okferr.Newf(okferr.InvalidInput, "%s has a code fence opened at body line %d that never closes — close it first",
			consumerRel, line)
	}
	for _, b := range wikisync.ParseSyncBlocks(doc.Body) {
		if b.ID != blockID {
			continue
		}
		if b.Source == source {
			return nil, okferr.Newf(okferr.InvalidInput, "%s already carries `%s` from %s — use sync-update to refresh it",
				consumerRel, blockID, source)
		}
		// Two blocks with one id read as one block to a human, and `sync-status --block` could not
		// tell them apart either.
		return nil, okferr.Newf(okferr.InvalidInput,
			"%s already carries a block `%s` from %s — the id would be ambiguous in this concept",
			consumerRel, blockID, syncOrQuestion(b.Source))
	}
	ownerAbs, err := catalogue.Abspath(ownerPath)
	if err != nil {
		return nil, err
	}
	consumerAbs, err := catalogue.Abspath(consumerPath)
	if err != nil {
		return nil, err
	}
	block, ok := renderChecked(layout, blockID, source, payload, ownerAbs, consumerAbs)
	if !ok {
		return nil, okferr.Newf(okferr.InvalidInput, "the block `%s` of %s: %s", blockID, ownerRel, unreadableReason)
	}
	next := doc.Head + strings.TrimRight(doc.Body, "\n") + "\n\n" + block + "\n"
	files := diffs.UnifiedDiffs([]diffs.PlanEntry{planEntry(consumerRel, stored, next)}, nil)

	w := newOut()
	defer w.Flush()
	if !a.JSON {
		printDiffs(w, files)
	}
	if apply {
		if err := diffs.WriteFileVerbatim(consumerPath, next); err != nil {
			return nil, err
		}
	}
	step := a.Rerun("--apply")
	if apply {
		step = "okf sync-status"
	}
	if a.JSON {
		envelope.Next(step)
		return pyjson.O("applied", apply, "consumer", consumerRel, "source", source, "id", blockID,
			"files", diffData(files)), nil
	}
	verb := "would insert"
	if apply {
		verb = "inserted"
	}
	fmt.Fprintf(w, "%s%s   %s#%s\nsync-insert: %s 1 block\n", syncVerb(apply, "insert", "inserted"), consumerRel, source, blockID, verb)
	if err := w.Flush(); err != nil {
		return nil, err
	}
	envelope.Next(step)
	return nil, nil
}

// runSyncUpdate is Python cmd_sync_update: re-render every outdated block from its canon owner.
// Blocks whose owner is gone or whose markers are broken are never written and always reported; a
// block edited in the consumer is reported and left alone unless --force discards the edit. The
// blocks that can be updated are written even when others are reported.
func runSyncUpdate(root string, a *cli.Args) (any, error) {
	target := a.String("target")
	if target != "" {
		if err := catalogue.RequireBundleDir(root, target); err != nil {
			return nil, err
		}
	}
	canon, found, err := wikisync.ScanSyncBlocks(root, target, syncFilter(a, "source"), syncFilter(a, "block"))
	if err != nil {
		return nil, err
	}
	apply, force := a.Bool("apply"), a.Bool("force")
	verb := "would update"
	if apply {
		verb = "updated"
	}

	layout, err := okflink.Open(root)
	if err != nil {
		return nil, err
	}
	var consumers []string // absolute paths in order of first block
	byConsumer := map[string][]wikisync.SyncHit{}
	var refused, unresolvable []wikisync.SyncHit
	var readOnly []okflink.ReadOnlyCount // consumers in published or external bundles: left as they are
	skippedPath := map[string]bool{}
	reasons := map[syncKey]string{} // why an unresolvable block is not written, when the status does not say
	reformat := map[syncKey]bool{}  // blocks that are current and differ from the rebased owner only in link form
	for _, h := range found {
		if h.Status == "synced" {
			if !linkFormDiffers(layout, h, canon) {
				continue
			}
			reformat[syncKey{h.Path, h.Block.Start}] = true
		}
		// A consumer in a published or external bundle is never written, whatever its status.
		if r, ro := layout.ReadOnly(h.Path); ro {
			if !skippedPath[h.Path] {
				skippedPath[h.Path] = true
				readOnly = okflink.CountReadOnly(readOnly, r)
			}
			continue
		}
		switch {
		case h.Status == "source-missing" || h.Status == "malformed":
			// Repairing or deleting a block whose owner is gone, or whose markers a human broke,
			// is a human decision, not a rewrite.
			unresolvable = append(unresolvable, h)
		case (h.Status == "consumer-modified" || h.Status == "both-changed") && !force:
			refused = append(refused, h)
		case !readsBack(layout, h, canon):
			// The block would end early, open a second block or turn malformed and hide every block
			// behind it. sync-insert refuses the same payload.
			reasons[syncKey{h.Path, h.Block.Start}] = unreadableReason
			unresolvable = append(unresolvable, h)
		default:
			if _, seen := byConsumer[h.Path]; !seen {
				consumers = append(consumers, h.Path)
			}
			byConsumer[h.Path] = append(byConsumer[h.Path], h)
		}
	}

	var updated, reformatted []wikisync.SyncHit
	var plan []diffs.PlanEntry
	for _, ap := range consumers {
		hits := byConsumer[ap]
		stored, ok, err := catalogue.ReadFileVerbatim(ap)
		if err != nil {
			return nil, err
		}
		if !ok {
			envelope.Note("skipping " + ap + " — not valid UTF-8")
			continue
		}
		next, ok := spliceSyncBlocks(layout, ap, stored, hits, canon)
		if !ok {
			envelope.Note("skipping " + ap + " — its sync blocks read differently in the stored bytes than in the scan; convert the line endings (for example to LF) and run it again")
			continue
		}
		for _, h := range hits {
			if reformat[syncKey{h.Path, h.Block.Start}] {
				reformatted = append(reformatted, h)
			} else {
				updated = append(updated, h)
			}
		}
		plan = append(plan, planEntry(hits[0].Rel, stored, next))
	}
	files := diffs.UnifiedDiffs(plan, nil)
	if apply {
		if err := diffs.WritePlan(root, plan); err != nil {
			return nil, err
		}
	}
	result := pyjson.O("applied", apply, "files", diffData(files), "updated", syncRows(updated, false),
		"reformatted", syncRows(reformatted, false), "refused", syncRows(refused, false), "unresolvable", unresolvableRows(unresolvable, reasons),
		"read_only", okflink.ReadOnlyData(readOnly))

	if !a.JSON {
		w := newOut()
		printDiffs(w, files)
		paint := textout.Stdout()
		for _, h := range updated {
			fmt.Fprintf(w, "%s%s   %s\n", syncVerb(apply, "update", "updated"), h.Rel, syncAddr(h.Block))
		}
		for _, h := range reformatted {
			fmt.Fprintf(w, "%s%s   %s  (link form only)\n", syncVerb(apply, "reformat", "reformatted"), h.Rel, syncAddr(h.Block))
		}
		for _, h := range refused {
			fmt.Fprintf(w, "%s%s   %s  (consumer copy modified — reconcile into the canon owner first, or --force to discard)\n",
				textout.Pad(paint("refused"), syncVerbWidth), h.Rel, syncAddr(h.Block))
		}
		for _, h := range unresolvable {
			reason := ""
			if r := reasons[syncKey{h.Path, h.Block.Start}]; r != "" {
				reason = "  (" + r + ")"
			}
			fmt.Fprintf(w, "%-*s%s   %s%s\n", syncVerbWidth, h.Status, h.Rel, syncAddr(h.Block), reason)
		}
		for _, c := range readOnly {
			fmt.Fprintln(w, c.Text())
		}
		reformattedNote := ""
		if len(reformatted) > 0 {
			reformattedNote = fmt.Sprintf(", %d reformatted", len(reformatted))
		}
		fmt.Fprintf(w, "sync-update: %s %s%s, %d refused, %d unresolvable\n", verb, textout.Plural(len(updated), "block", "blocks"),
			reformattedNote, len(refused), len(unresolvable))
		if err := w.Flush(); err != nil {
			return nil, err
		}
	}
	switch {
	case len(updated)+len(reformatted) == 0:
	case apply:
		envelope.Next("okf sync-status")
	default:
		envelope.Next(a.Rerun("--apply"))
	}
	if len(refused) > 0 || len(unresolvable) > 0 {
		return nil, okferr.WithResult(okferr.Drift, "", result)
	}
	if a.JSON {
		return result, nil
	}
	return nil, nil
}

// syncKey addresses one block of one consumer: its absolute path and the offset of the block.
type syncKey struct {
	path  string
	start int
}

// linkFormDiffers reports a current block whose payload is not the owner's payload rebased for the
// consumer: the two read the same (they hash alike) and differ in link form only.
func linkFormDiffers(layout *okflink.Layout, h wikisync.SyncHit, canon wikisync.CanonIndex) bool {
	rel := strings.TrimLeft(h.Block.Source, "/")
	payload, ok := canon[wikisync.CanonKey{Rel: rel, ID: h.Block.ID}]
	if !ok {
		return false
	}
	rebased := linkscan.Rebase(layout, payload, catalogue.Join(layout.Root(), rel), h.Path)
	return strings.Trim(rebased, "\n") != strings.Trim(h.Block.Payload, "\n")
}

// spliceSyncBlocks is stored with the blocks of hits re-rendered from the canon index, false when
// the stored bytes do not carry the blocks the scan saw.
//
// Python cuts the spans from the scan, which reads through universal newlines, and splices them
// into the verbatim text: in a CRLF file every offset behind the first line ending is off and the
// splice corrupts the file. Here the spans come from the stored text itself; the scan's reading of
// it only pairs each hit with its stored block.
func spliceSyncBlocks(layout *okflink.Layout, consumerAbs, stored string, hits []wikisync.SyncHit, canon wikisync.CanonIndex) (string, bool) {
	doc := frontmatter.Read(stored)
	blocks := wikisync.ParseSyncBlocks(doc.Body)
	scanned := wikisync.ParseSyncBlocks(frontmatter.Read(catalogue.DecodeText([]byte(stored))).Body)
	if len(blocks) != len(scanned) {
		return "", false
	}
	want := make(map[int]bool, len(hits))
	for _, h := range hits {
		want[h.Block.Start] = true
	}
	var out strings.Builder
	last, done := 0, 0
	for i, s := range scanned {
		b := blocks[i]
		if b.ID != s.ID || b.Source != s.Source || b.Hash != s.Hash || b.MarkerParsed != s.MarkerParsed || b.Malformed != s.Malformed ||
			catalogue.DecodeText([]byte(b.Payload)) != s.Payload {
			return "", false
		}
		if !want[s.Start] {
			continue
		}
		rel := strings.TrimLeft(s.Source, "/")
		ownerAbs := catalogue.Join(layout.Root(), rel)
		payload := canon[wikisync.CanonKey{Rel: rel, ID: s.ID}]
		out.WriteString(doc.Body[last:b.Start])
		block, ok := renderChecked(layout, s.ID, s.Source, payload, ownerAbs, consumerAbs)
		if !ok {
			return "", false
		}
		out.WriteString(block)
		last = b.End
		done++
	}
	if done != len(hits) {
		return "", false
	}
	out.WriteString(doc.Body[last:])
	return doc.Head + out.String(), true
}
