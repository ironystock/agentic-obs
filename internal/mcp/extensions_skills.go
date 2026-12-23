package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// SkillsExtensionID is the official Skills over MCP extension identifier (SEP-2640).
const SkillsExtensionID = "io.modelcontextprotocol/skills"

// SkillFileMetadata describes one file inside an Agent Skill directory with SHA-256 verification.
type SkillFileMetadata struct {
	Path      string `json:"path"`
	URI       string `json:"uri"`
	MIMEType  string `json:"mimeType"`
	SizeBytes int    `json:"sizeBytes"`
	SHA256    string `json:"sha256"`
}

// SkillEntry describes a discoverable Agent Skill published over MCP.
type SkillEntry struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	URI         string              `json:"uri"`
	Files       []SkillFileMetadata `json:"files"`
}

// SkillsListParams is the JSON-RPC params struct for the SEP-2640 `skills/list` method.
type SkillsListParams struct {
	mcpsdk.ParamsBase
	Cursor string `json:"cursor,omitempty"`
}

// SkillsListResult is the JSON-RPC response for `skills/list`.
type SkillsListResult struct {
	mcpsdk.ResultBase
	Skills []SkillEntry `json:"skills"`
}

// SkillRegistry indexes embedded Agent Skills with SHA-256 file manifests.
type SkillRegistry struct {
	entries []SkillEntry
	byURI   map[string][]byte
	mimeURI map[string]string
}

// LoadSkills scans skillsFS (expecting skills/<name>/SKILL.md) and builds SHA-256 digests.
func LoadSkills(skillsFS fs.FS) (*SkillRegistry, error) {
	reg := &SkillRegistry{
		byURI:   make(map[string][]byte),
		mimeURI: make(map[string]string),
	}

	root := "skills"
	dirs, err := fs.ReadDir(skillsFS, root)
	if err != nil {
		return reg, err
	}

	for _, d := range dirs {
		if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		skillName := d.Name()
		skillDir := path.Join(root, skillName)
		skillMDPath := path.Join(skillDir, "SKILL.md")
		mdBytes, err := fs.ReadFile(skillsFS, skillMDPath)
		if err != nil {
			continue
		}

		metaName, metaDesc := parseSkillFrontmatter(mdBytes)
		if metaName == "" {
			metaName = skillName
		}

		entry := SkillEntry{
			Name:        metaName,
			Description: metaDesc,
			URI:         fmt.Sprintf("skill://%s/SKILL.md", metaName),
		}

		_ = fs.WalkDir(skillsFS, skillDir, func(p string, de fs.DirEntry, walkErr error) error {
			if walkErr != nil || de.IsDir() {
				return nil
			}
			raw, rerr := fs.ReadFile(skillsFS, p)
			if rerr != nil {
				return nil
			}
			rel := strings.TrimPrefix(p, skillDir+"/")
			uri := fmt.Sprintf("skill://%s/%s", metaName, rel)
			sum := sha256.Sum256(raw)
			mime := "text/markdown"
			if !strings.HasSuffix(strings.ToLower(rel), ".md") {
				mime = "text/plain"
			}

			entry.Files = append(entry.Files, SkillFileMetadata{
				Path:      rel,
				URI:       uri,
				MIMEType:  mime,
				SizeBytes: len(raw),
				SHA256:    hex.EncodeToString(sum[:]),
			})
			reg.byURI[uri] = raw
			reg.mimeURI[uri] = mime
			return nil
		})

		reg.entries = append(reg.entries, entry)
	}

	slices.SortFunc(reg.entries, func(a, b SkillEntry) int {
		return strings.Compare(a.Name, b.Name)
	})
	return reg, nil
}

// List returns all indexed skills.
func (r *SkillRegistry) List() []SkillEntry {
	if r == nil {
		return nil
	}
	return slices.Clone(r.entries)
}

// Read returns raw file content and MIME type for a skill:// URI.
func (r *SkillRegistry) Read(uri string) ([]byte, string, bool) {
	if r == nil {
		return nil, "", false
	}
	data, ok := r.byURI[uri]
	return data, r.mimeURI[uri], ok
}

func (s *Server) registerSkillsExtension() error {
	// Register SEP-2640 custom JSON-RPC method: skills/list
	if err := mcpsdk.AddReceivingCustomMethod(s.mcpServer, "skills/list",
		func(_ context.Context, _ *mcpsdk.ServerSession, _ *SkillsListParams) (*SkillsListResult, error) {
			return &SkillsListResult{Skills: s.skills.List()}, nil
		}); err != nil {
		return err
	}

	// Register skill:// concrete resources + template for progressive disclosure via resources/read.
	s.mcpServer.AddResourceTemplate(&mcpsdk.ResourceTemplate{
		URITemplate: "skill://{skill}/{path}",
		Name:        "agent-skill",
		Title:       "OBS Agent Skill File",
		Description: "Progressive-disclosure Agent Skill instructions (SEP-2640)",
		MIMEType:    "text/markdown",
	}, s.handleReadSkillResource)

	for _, sk := range s.skills.List() {
		for _, f := range sk.Files {
			s.mcpServer.AddResource(&mcpsdk.Resource{
				URI:         f.URI,
				Name:        sk.Name + "/" + f.Path,
				Title:       "Skill: " + sk.Name,
				Description: sk.Description,
				MIMEType:    f.MIMEType,
				Size:        int64(f.SizeBytes),
				Icons:       BrandIcons(),
				Meta: mcpsdk.Meta{
					SkillsExtensionID: map[string]any{
						"skill":  sk.Name,
						"sha256": f.SHA256,
					},
				},
			}, s.handleReadSkillResource)
		}
	}
	return nil
}

func (s *Server) handleReadSkillResource(_ context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
	data, mime, ok := s.skills.Read(req.Params.URI)
	if !ok {
		return nil, fmt.Errorf("skill resource %q not found", req.Params.URI)
	}
	return &mcpsdk.ReadResourceResult{
		Contents: []*mcpsdk.ResourceContents{
			{
				URI:      req.Params.URI,
				MIMEType: mime,
				Text:     string(data),
			},
		},
	}, nil
}

func parseSkillFrontmatter(data []byte) (name, desc string) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "---" {
		return "", ""
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "---" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok {
			val := strings.Trim(strings.TrimSpace(v), `"'`)
			switch strings.TrimSpace(k) {
			case "name":
				name = val
			case "description":
				desc = val
			}
		}
	}
	return name, desc
}
