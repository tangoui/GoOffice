package pptx

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/opc"
	"onepage-office/internal/core/ooxml/xmlx"
)

type MediaKind string

const (
	AudioMedia      MediaKind = "audio"
	VideoMedia      MediaKind = "video"
	NarrationMedia  MediaKind = "narration"
	BackgroundMedia MediaKind = "background"
)

const (
	officeMediaRel      = "http://schemas.microsoft.com/office/2007/relationships/media"
	mediaExtension      = "{DAA4B4D4-9D01-445F-83BA-BF1CC251C50A}"
	backgroundMusicName = "OnePage Background Music · "
	narrationName       = "OnePage Office 旁白 · "
)

type MediaAsset struct {
	Name, Extension string
	FileURL         string
	part            *opc.Part
}

func (a MediaAsset) Data() []byte {
	if a.part == nil {
		return nil
	}
	return a.part.Data()
}

type SlideMedia struct {
	Kind    MediaKind
	Picture *Pic
	Asset   MediaAsset
	Auto    bool
}

var audioFormats = map[string]string{
	".aac": "audio/aac", ".aif": "audio/aiff", ".aiff": "audio/aiff",
	".flac": "audio/flac", ".m4a": "audio/mp4", ".mp3": "audio/mpeg",
	".ogg": "audio/ogg", ".opus": "audio/ogg", ".wav": "audio/wav", ".wma": "audio/x-ms-wma",
}
var videoFormats = map[string]string{
	".avi": "video/x-msvideo", ".m4v": "video/mp4", ".mkv": "video/x-matroska",
	".mov": "video/quicktime", ".mp4": "video/mp4", ".mpeg": "video/mpeg",
	".mpg": "video/mpeg", ".webm": "video/webm", ".wmv": "video/x-ms-wmv",
}

func (s *Slide) mediaAsset(id, name string, types ...string) MediaAsset {
	if id == "" || s.pres == nil {
		return MediaAsset{}
	}
	for _, rel := range s.pres.pkg.Rels(s.part) {
		if rel.ID != id || rel.External || !slices.Contains(types, rel.Type) {
			continue
		}
		target := opc.Resolve(s.part, rel.Target)
		part := s.pres.pkg.Part(target)
		if part == nil {
			break
		}
		if name == "" {
			name = path.Base(target)
		}
		return MediaAsset{Name: name, Extension: strings.ToLower(path.Ext(target)), part: part}
	}
	return MediaAsset{}
}

// Media returns embedded and locally linked media in slide shape order.
// Reading the media list does not open linked files.
func (s *Slide) Media() []SlideMedia {
	if s.pres == nil {
		return nil
	}
	p := s.pres
	automatic := p.automaticMedia(s.root.Child(p.p, "timing"))
	var out []SlideMedia
	walkShapes(s.Shapes, func(shape Shape) {
		pic, ok := shape.(*Pic)
		if !ok || pic.source == nil {
			return
		}
		nv := pic.source.Child(p.p, "nvPicPr").Child(p.p, "nvPr")
		for _, kind := range []MediaKind{VideoMedia, AudioMedia} {
			file := nv.Child(p.a, string(kind)+"File")
			if file == nil {
				continue
			}
			embedded := find(nv, p14, "media")
			asset := s.mediaAsset(embedded.Get(p.r, "embed"), pic.Name, officeMediaRel)
			if asset.part == nil {
				asset = s.mediaAsset(file.Get(p.r, "link"), pic.Name, p.r+"/"+string(kind))
			}
			name := strings.TrimPrefix(asset.Name, narrationName)
			isNarration := kind == AudioMedia && strings.HasPrefix(pic.Name, narrationName)
			isBackground := kind == AudioMedia && strings.HasPrefix(pic.Name, backgroundMusicName)
			if isNarration {
				kind, asset.Name = NarrationMedia, name
			}
			if asset.part == nil {
				asset = s.linkedMediaAsset(file.Get(p.r, "link"), pic.Name, kind)
			}
			if isBackground {
				kind, asset.Name = BackgroundMedia, strings.TrimPrefix(pic.Name, backgroundMusicName)
			}
			if asset.part != nil || asset.FileURL != "" {
				out = append(out, SlideMedia{Kind: kind, Picture: pic, Asset: asset, Auto: asset.part != nil && (isNarration || isBackground || automatic[pic.ID])})
			}
			return
		}
	})
	return out
}

func (s *Slide) linkMedia(kind MediaKind, name string, data []byte) (string, string, error) {
	if s.pres == nil || len(data) == 0 {
		return "", "", fmt.Errorf("没有可嵌入的媒体内容")
	}
	p := s.pres
	ext := strings.ToLower(path.Ext(name))
	formats := audioFormats
	if kind == VideoMedia {
		formats = videoFormats
	}
	content := formats[ext]
	if content == "" {
		return "", "", fmt.Errorf("不支持该媒体格式 %q", ext)
	}
	sum := sha256.Sum256(data)
	part := path.Join(path.Dir(p.main), "media", fmt.Sprintf("media-%x%s", sum[:12], ext))
	if p.pkg.Part(part) == nil {
		p.pkg.AddPart(part, content, data)
	}
	id := func(kind string) string {
		target := partTarget(part)
		for _, rel := range p.pkg.Rels(s.part) {
			if !rel.External && rel.Type == kind && opc.Resolve(s.part, rel.Target) == part {
				return rel.ID
			}
		}
		return p.pkg.AddRel(s.part, kind, target)
	}
	legacy := id(p.r + "/" + string(kind))
	embedded := id(officeMediaRel)
	if legacy == "" || embedded == "" {
		return "", "", fmt.Errorf("无法创建媒体关系")
	}
	return legacy, embedded, nil
}

func (s *Slide) AddMedia(kind MediaKind, name string, data, poster []byte, x dml.Xfrm) (*Pic, error) {
	if kind != AudioMedia && kind != VideoMedia && kind != NarrationMedia && kind != BackgroundMedia {
		return nil, fmt.Errorf("不支持该媒体类型 %q", kind)
	}
	if len(poster) == 0 {
		poster = mediaPoster(kind)
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(poster)); err != nil || (format != "png" && format != "jpeg" && format != "gif") {
		return nil, fmt.Errorf("无法读取媒体封面")
	}
	fileKind := kind
	if kind == NarrationMedia || kind == BackgroundMedia {
		fileKind = AudioMedia
	}
	legacy, embedded, err := s.linkMedia(fileKind, name, data)
	if err != nil {
		return nil, err
	}
	if kind == NarrationMedia {
		name = narrationName + name
	} else if kind == BackgroundMedia {
		name = backgroundMusicName + name
	}
	return s.makeMediaPicture(fileKind, name, legacy, embedded, poster, x)
}

func (s *Slide) makeMediaPicture(kind MediaKind, name, legacy, embedded string, poster []byte, x dml.Xfrm) (*Pic, error) {
	pic, err := s.AddPicture(poster, name, x)
	if err != nil {
		return nil, err
	}
	p := s.pres
	tree := s.root.Child(p.p, "cSld").Child(p.p, "spTree")
	node := p.writePic(tree, pic)
	nv := node.Child(p.p, "nvPicPr")
	identity := nv.Child(p.p, "cNvPr")
	click := xmlx.NewElement(identity, p.a, "a", "hlinkClick")
	click.SetAttr(p.r, "r", "id", "")
	click.SetAttr("", "", "action", "ppaction://media")
	identity.Children = append(identity.Children, click)
	props := nv.Child(p.p, "nvPr")
	file := xmlx.NewElement(props, p.a, "a", string(kind)+"File")
	file.SetAttr(p.r, "r", "link", legacy)
	extList := p.node(props, "extLst")
	ext := p.node(&extList, "ext")
	ext.SetAttr("", "", "uri", mediaExtension)
	media := xmlx.NewElement(&ext, p14, "p14", "media")
	media.SetAttr(p.r, "r", "embed", embedded)
	ext.Children = []xmlx.Node{media}
	extList.Children = []xmlx.Node{ext}
	props.Children = []xmlx.Node{file}
	if embedded != "" {
		props.Children = append(props.Children, extList)
	}
	pic.source = &node
	return pic, nil
}

func (s *Slide) SetNarration(name string, data []byte) error {
	existing := s.Media()
	if len(data) != 0 {
		if _, err := s.AddMedia(NarrationMedia, name, data, nil, dml.Xfrm{OffX: -457200, ExtCX: 457200, ExtCY: 457200}); err != nil {
			return err
		}
	}
	for _, item := range existing {
		if item.Kind == NarrationMedia {
			s.RemoveShape(item.Picture.ID)
		}
	}
	return nil
}

func mediaPoster(kind MediaKind) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 160, 90))
	ink := color.NRGBA{R: 250, G: 250, B: 252, A: 255}
	draw.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{R: 40, G: 46, B: 56, A: 255}), image.Point{}, draw.Src)
	if kind == AudioMedia || kind == NarrationMedia {
		for i, height := range []int{14, 28, 44, 30, 16} {
			x := 53 + 11*i
			draw.Draw(img, image.Rect(x, 45-height/2, x+6, 45+height/2), image.NewUniform(ink), image.Point{}, draw.Src)
		}
	} else {
		for x := 65; x < 101; x++ {
			half := (101 - x) * 2 / 3
			for y := 45 - half; y <= 45+half; y++ {
				img.SetNRGBA(x, y, ink)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// AddLinkedMedia inserts a media player placeholder with an external file relationship.
func (s *Slide) AddLinkedMedia(kind MediaKind, filename string, x dml.Xfrm) (*Pic, error) {
	prefix := ""
	if kind == BackgroundMedia {
		kind, prefix = AudioMedia, backgroundMusicName
	}
	if s.pres == nil || !filepath.IsAbs(filename) || !linkedMediaExtension(kind, filepath.Ext(filename)) {
		return nil, fmt.Errorf("unsupported local media path")
	}
	location := filepath.ToSlash(filename)
	if !strings.HasPrefix(location, "/") {
		location = "/" + location
	}
	address := (&url.URL{Scheme: "file", Path: location}).String()
	p := s.pres
	link := p.pkg.AddRelationship(s.part, opc.Rel{Type: p.r + "/" + string(kind), Target: address, External: true})
	if link == "" {
		return nil, fmt.Errorf("could not create media relationship")
	}
	return s.makeMediaPicture(kind, prefix+filepath.Base(filename), link, "", mediaPoster(kind), x)
}

func (s *Slide) linkedMediaAsset(id, name string, kind MediaKind) MediaAsset {
	for _, rel := range s.pres.pkg.Rels(s.part) {
		if rel.ID != id || !rel.External || rel.Type != s.pres.r+"/"+string(kind) || !localFileURL(rel.Target) {
			continue
		}
		value, _ := url.Parse(rel.Target)
		ext := strings.ToLower(path.Ext(value.Path))
		if linkedMediaExtension(kind, ext) {
			return MediaAsset{Name: name, Extension: ext, FileURL: rel.Target}
		}
	}
	return MediaAsset{}
}

func linkedMediaExtension(kind MediaKind, ext string) bool {
	extension := strings.ToLower(ext)
	switch kind {
	case AudioMedia:
		return audioFormats[extension] != ""
	case VideoMedia:
		return videoFormats[extension] != ""
	default:
		return false
	}
}

// SetBackgroundMusic adds or replaces the soundtrack at the start of the deck.
func (p *Presentation) SetBackgroundMusic(name string, data []byte, linked bool) error {
	if len(p.Slides) == 0 {
		return fmt.Errorf("presentation has no slides")
	}
	first := p.Slides[0]
	x := dml.Xfrm{OffX: -457200, ExtCX: 457200, ExtCY: 457200}
	var pic *Pic
	var err error
	if linked {
		pic, err = first.AddLinkedMedia(BackgroundMedia, name, x)
	} else {
		pic, err = first.AddMedia(BackgroundMedia, name, data, nil, x)
	}
	if err != nil {
		return err
	}
	for _, slide := range p.Slides {
		for _, clip := range slide.Media() {
			if clip.Kind == BackgroundMedia && clip.Picture != pic {
				slide.RemoveShape(clip.Picture.ID)
			}
		}
	}
	return nil
}

// BackgroundMusic returns the embedded or externally linked soundtrack.
func (p *Presentation) BackgroundMusic() (MediaAsset, bool) {
	if len(p.Slides) == 0 {
		return MediaAsset{}, false
	}
	for _, clip := range p.Slides[0].Media() {
		if clip.Kind == BackgroundMedia {
			return clip.Asset, true
		}
	}
	return MediaAsset{}, false
}
