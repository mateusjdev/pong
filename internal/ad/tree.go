package ad

import (
	"fmt"
	"sort"
	"strings"

	"github.com/go-ldap/ldap/v3"

	"mateusjdev/pong/internal/config"
)

// CheckState represents the tri-state checkbox value of a tree node.
type CheckState int

const (
	CheckNone CheckState = iota
	CheckPartial
	CheckAll
)

// NodeKind identifies the type of a node in the AD tree.
type NodeKind int

const (
	NodeRoot NodeKind = iota
	NodeContainer
	NodeComputer
)

// ComputerRecord holds the raw LDAP attributes fetched for an enabled AD computer.
type ComputerRecord struct {
	DN             string
	CN             string
	Name           string
	SAMAccountName string
	DNSHostName    string
}

// ContainerSeg represents one OU or container segment relative to the domain base DN.
type ContainerSeg struct {
	Label string
	DN    string
}

// TreeNode represents the root domain, an OU/container, or an enabled computer.
type TreeNode struct {
	ID            string
	Kind          NodeKind
	Label         string
	DN            string
	RelPath       string
	Domain        string
	Hostname      string
	Exists        bool
	Selected      bool
	Expanded      bool
	Children      []*TreeNode
	Parent        *TreeNode
	NewCount      int
	ExistingCount int
}

// FlatRow is one visible row when rendering the tree as a flat scrollable list.
type FlatRow struct {
	Node    *TreeNode
	Depth   int
	Matched bool
}

// DomainToBaseDN converts a DNS domain name like "corp.example.local" to "DC=corp,DC=example,DC=local".
func DomainToBaseDN(domain string) string {
	domain = strings.TrimSpace(domain)
	domain = strings.Trim(domain, ".")
	if domain == "" {
		return ""
	}
	parts := strings.Split(domain, ".")
	dcs := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		dcs = append(dcs, "DC="+p)
	}
	return strings.Join(dcs, ",")
}

// ExtractHostname chooses the short hostname for an AD computer object.
// It prefers the prefix of dNSHostName when it matches domain (preserving names > 15 chars),
// falling back to cn, name, and sAMAccountName without its trailing '$'.
func ExtractHostname(rec ComputerRecord, domain string) string {
	dnsName := strings.TrimSpace(rec.DNSHostName)
	dom := strings.Trim(strings.TrimSpace(domain), ".")
	if dnsName != "" && dom != "" {
		suffix := "." + strings.ToLower(dom)
		if strings.HasSuffix(strings.ToLower(dnsName), suffix) {
			prefix := strings.TrimSpace(dnsName[:len(dnsName)-len(suffix)])
			if prefix != "" && !strings.Contains(prefix, ".") {
				return prefix
			}
		}
	}
	if cn := strings.TrimSpace(rec.CN); cn != "" {
		return cn
	}
	if name := strings.TrimSpace(rec.Name); name != "" {
		return name
	}
	sam := strings.TrimSpace(rec.SAMAccountName)
	return strings.TrimSuffix(sam, "$")
}

// ParseContainerPath extracts the top-down OU/container segments between baseDN and a computer DN.
// It uses RFC 4514 parsing via ldap.ParseDN so escaped commas in OU names are preserved accurately.
func ParseContainerPath(computerDN, baseDN string) ([]ContainerSeg, string, error) {
	parsed, err := ldap.ParseDN(strings.TrimSpace(computerDN))
	if err != nil {
		return nil, "", fmt.Errorf("parse computer DN %q: %w", computerDN, err)
	}
	if len(parsed.RDNs) == 0 {
		return nil, "", fmt.Errorf("empty computer DN")
	}

	baseLen := 0
	if trimmedBase := strings.TrimSpace(baseDN); trimmedBase != "" {
		parsedBase, bErr := ldap.ParseDN(trimmedBase)
		if bErr != nil {
			return nil, "", fmt.Errorf("parse base DN %q: %w", baseDN, bErr)
		}
		baseLen = len(parsedBase.RDNs)
		if len(parsed.RDNs) < baseLen {
			return nil, "", fmt.Errorf("DN %q is outside base DN %q", computerDN, baseDN)
		}
		if baseLen > 0 {
			tail := &ldap.DN{RDNs: parsed.RDNs[len(parsed.RDNs)-baseLen:]}
			if !tail.EqualFold(parsedBase) {
				return nil, "", fmt.Errorf("DN %q is outside base DN %q", computerDN, baseDN)
			}
		}
	}

	// parsed.RDNs[0] is the computer leaf (e.g. CN=PC-01).
	// Remaining RDNs up to baseLen are containers ordered bottom-up.
	limit := len(parsed.RDNs) - baseLen
	if limit <= 1 {
		return nil, "", nil
	}

	segs := make([]ContainerSeg, 0, limit-1)
	labels := make([]string, 0, limit-1)
	for idx := limit - 1; idx >= 1; idx-- {
		rdn := parsed.RDNs[idx]
		label := ""
		if len(rdn.Attributes) > 0 {
			label = strings.TrimSpace(rdn.Attributes[0].Value)
		}
		if label == "" {
			continue
		}
		segDN := (&ldap.DN{RDNs: parsed.RDNs[idx:]}).String()
		segs = append(segs, ContainerSeg{Label: label, DN: segDN})
		labels = append(labels, label)
	}
	return segs, strings.Join(labels, "/"), nil
}

// BuildTree constructs a pruned, sorted tree from enabled AD computer records.
// Only containers holding at least one computer are created.
// Root starts expanded, child containers start collapsed, and all nodes start unchecked.
func BuildTree(domain, baseDN string, records []ComputerRecord, existingKeys map[string]bool) *TreeNode {
	dom := strings.TrimSpace(domain)
	root := &TreeNode{
		ID:       "root",
		Kind:     NodeRoot,
		Label:    dom,
		DN:       strings.TrimSpace(baseDN),
		Domain:   dom,
		Expanded: true,
	}

	containers := map[string]*TreeNode{
		"root": root,
	}
	seenHosts := make(map[string]bool, len(records))

	for _, rec := range records {
		hostname := ExtractHostname(rec, dom)
		if hostname == "" {
			continue
		}
		entry := config.HostEntry{Hostname: hostname, Domain: dom}
		key := strings.ToLower(entry.FQDN())
		if key == "" || seenHosts[key] {
			continue
		}
		seenHosts[key] = true

		segs, relPath, err := ParseContainerPath(rec.DN, baseDN)
		if err != nil {
			// Fall back to placing under root if DN is malformed or outside baseDN.
			segs = nil
			relPath = ""
		}

		parent := root
		for _, seg := range segs {
			id := strings.ToLower(seg.DN)
			child, ok := containers[id]
			if !ok {
				segRel := seg.Label
				if parent.RelPath != "" {
					segRel = parent.RelPath + "/" + seg.Label
				}
				child = &TreeNode{
					ID:       id,
					Kind:     NodeContainer,
					Label:    seg.Label,
					DN:       seg.DN,
					RelPath:  segRel,
					Domain:   dom,
					Expanded: false,
					Parent:   parent,
				}
				containers[id] = child
				parent.Children = append(parent.Children, child)
			}
			parent = child
		}

		exists := existingKeys[key]
		comp := &TreeNode{
			ID:       key,
			Kind:     NodeComputer,
			Label:    hostname,
			DN:       strings.TrimSpace(rec.DN),
			RelPath:  relPath,
			Domain:   dom,
			Hostname: hostname,
			Exists:   exists,
			Selected: false,
			Parent:   parent,
		}
		parent.Children = append(parent.Children, comp)
	}

	finalizeTree(root)
	return root
}

func finalizeTree(n *TreeNode) {
	if n == nil {
		return
	}
	if n.Kind == NodeComputer {
		if n.Exists {
			n.ExistingCount = 1
			n.NewCount = 0
		} else {
			n.ExistingCount = 0
			n.NewCount = 1
		}
		return
	}

	sort.SliceStable(n.Children, func(i, j int) bool {
		a, b := n.Children[i], n.Children[j]
		aIsContainer := a.Kind != NodeComputer
		bIsContainer := b.Kind != NodeComputer
		if aIsContainer != bIsContainer {
			return aIsContainer
		}
		la := strings.ToLower(a.Label)
		lb := strings.ToLower(b.Label)
		if la != lb {
			return la < lb
		}
		return a.Label < b.Label
	})

	newTotal := 0
	existingTotal := 0
	for _, c := range n.Children {
		finalizeTree(c)
		newTotal += c.NewCount
		existingTotal += c.ExistingCount
	}
	n.NewCount = newTotal
	n.ExistingCount = existingTotal
}

// NodeCheckState computes the tri-state selection status for a node,
// considering only non-existing computers in its subtree.
func NodeCheckState(n *TreeNode) CheckState {
	if n == nil {
		return CheckNone
	}
	if n.Kind == NodeComputer {
		if !n.Exists && n.Selected {
			return CheckAll
		}
		return CheckNone
	}
	if n.NewCount == 0 {
		return CheckNone
	}
	selected := SelectedCount(n)
	if selected == 0 {
		return CheckNone
	}
	if selected >= n.NewCount {
		return CheckAll
	}
	return CheckPartial
}

// SelectedCount returns the number of selected non-existing computers under n.
func SelectedCount(n *TreeNode) int {
	if n == nil {
		return 0
	}
	if n.Kind == NodeComputer {
		if !n.Exists && n.Selected {
			return 1
		}
		return 0
	}
	total := 0
	for _, c := range n.Children {
		total += SelectedCount(c)
	}
	return total
}

// ToggleNode toggles selection of a computer (if not existing) or cascades
// selection/deselection across all non-existing computers in a container/root.
func ToggleNode(n *TreeNode) {
	if n == nil {
		return
	}
	if n.Kind == NodeComputer {
		if !n.Exists {
			n.Selected = !n.Selected
		}
		return
	}
	if n.NewCount == 0 {
		return
	}
	target := NodeCheckState(n) != CheckAll
	setSubtreeSelected(n, target)
}

func setSubtreeSelected(n *TreeNode, selected bool) {
	if n == nil {
		return
	}
	if n.Kind == NodeComputer {
		if !n.Exists {
			n.Selected = selected
		}
		return
	}
	for _, c := range n.Children {
		setSubtreeSelected(c, selected)
	}
}

// ToggleAllVisible toggles selection for all non-existing computers in the visible rows.
// If every visible non-existing computer is already selected, all are deselected; otherwise all are selected.
func ToggleAllVisible(rows []FlatRow) {
	var comps []*TreeNode
	allSelected := true
	seen := make(map[string]bool)
	for _, r := range rows {
		collectComputers(r.Node, r.Node.Kind != NodeComputer, seen, func(c *TreeNode) {
			if c.Exists {
				return
			}
			comps = append(comps, c)
			if !c.Selected {
				allSelected = false
			}
		})
	}
	if len(comps) == 0 {
		return
	}
	target := !allSelected
	for _, c := range comps {
		c.Selected = target
	}
}

func collectComputers(n *TreeNode, recurse bool, seen map[string]bool, fn func(*TreeNode)) {
	if n == nil {
		return
	}
	if n.Kind == NodeComputer {
		if !seen[n.ID] {
			seen[n.ID] = true
			fn(n)
		}
		return
	}
	if !recurse {
		return
	}
	for _, c := range n.Children {
		collectComputers(c, true, seen, fn)
	}
}

// VisibleRows flattens the tree for display.
// Without a filter, it follows each container's Expanded flag.
// With a filter, matching nodes and all their ancestors are shown so hierarchy is preserved.
func VisibleRows(root *TreeNode, filter string) []FlatRow {
	if root == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(filter))
	var rows []FlatRow
	if q == "" {
		flattenNormal(root, 0, &rows)
		return rows
	}
	flattenFiltered(root, 0, q, &rows)
	return rows
}

func flattenNormal(n *TreeNode, depth int, out *[]FlatRow) {
	*out = append(*out, FlatRow{Node: n, Depth: depth})
	if n.Kind == NodeComputer || !n.Expanded {
		return
	}
	for _, c := range n.Children {
		flattenNormal(c, depth+1, out)
	}
}

func matchesFilter(n *TreeNode, q string) bool {
	if n.Kind == NodeRoot {
		return strings.Contains(strings.ToLower(n.Label), q)
	}
	if strings.Contains(strings.ToLower(n.Label), q) {
		return true
	}
	if n.RelPath != "" && strings.Contains(strings.ToLower(n.RelPath), q) {
		return true
	}
	if n.Hostname != "" && strings.Contains(strings.ToLower(n.Hostname), q) {
		return true
	}
	return false
}

func flattenFiltered(n *TreeNode, depth int, q string, out *[]FlatRow) bool {
	selfMatch := matchesFilter(n, q)
	if n.Kind == NodeComputer {
		if selfMatch {
			*out = append(*out, FlatRow{Node: n, Depth: depth, Matched: true})
			return true
		}
		return false
	}

	idx := len(*out)
	*out = append(*out, FlatRow{Node: n, Depth: depth, Matched: selfMatch})

	childMatched := false
	for _, c := range n.Children {
		if flattenFiltered(c, depth+1, q, out) {
			childMatched = true
		}
	}

	if !selfMatch && !childMatched {
		*out = (*out)[:idx]
		return false
	}
	return true
}

// SelectedEntries returns HostEntry records for all selected non-existing computers in the tree.
// Note is populated with the computer's relative OU/container path.
func SelectedEntries(root *TreeNode) []config.HostEntry {
	var out []config.HostEntry
	collectSelectedEntries(root, &out)
	return out
}

func collectSelectedEntries(n *TreeNode, out *[]config.HostEntry) {
	if n == nil {
		return
	}
	if n.Kind == NodeComputer {
		if n.Selected && !n.Exists {
			*out = append(*out, config.HostEntry{
				Hostname: n.Hostname,
				Domain:   n.Domain,
				Note:     n.RelPath,
			})
		}
		return
	}
	for _, c := range n.Children {
		collectSelectedEntries(c, out)
	}
}

// SkippedExistingCount counts existing computers directly inside containers
// where all new computers in that container's subtree are selected.
// This avoids counting existing computers from unselected sibling containers
// that happen to have zero new computers.
func SkippedExistingCount(root *TreeNode) int {
	if root == nil {
		return 0
	}
	total := 0
	if root.Kind == NodeContainer && root.NewCount > 0 && NodeCheckState(root) == CheckAll {
		for _, c := range root.Children {
			if c.Kind == NodeComputer && c.Exists {
				total++
			}
		}
	}
	for _, c := range root.Children {
		if c.Kind != NodeComputer {
			total += SkippedExistingCount(c)
		}
	}
	return total
}
