package pptx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	slideWidth  = 12192000
	slideHeight = 6858000
)

func Write(writer io.Writer, drawing Drawing) error {
	if err := drawing.Validate(); err != nil {
		return err
	}

	archive := zip.NewWriter(writer)
	files := map[string]string{
		"[Content_Types].xml":                          contentTypes(len(drawing.Slides)),
		"_rels/.rels":                                  rootRels(),
		"docProps/app.xml":                             appProperties(),
		"docProps/core.xml":                            coreProperties(),
		"ppt/presentation.xml":                         presentationXML(len(drawing.Slides)),
		"ppt/_rels/presentation.xml.rels":              presentationRels(len(drawing.Slides)),
		"ppt/slideMasters/slideMaster1.xml":            slideMaster(),
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": slideMasterRels(),
		"ppt/slideLayouts/slideLayout1.xml":            slideLayout(),
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": slideLayoutRels(),
		"ppt/theme/theme1.xml":                         theme(),
	}
	for index, slide := range drawing.Slides {
		files[fmt.Sprintf("ppt/slides/slide%d.xml", index+1)] = slideXML(slide)
		files[fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", index+1)] = slideRels()
	}

	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		file, err := archive.Create(path)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(file, files[path]); err != nil {
			return err
		}
	}
	return archive.Close()
}

func slideXML(slide Slide) string {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	builder.WriteString(`<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree>`)
	builder.WriteString(`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`)
	builder.WriteString(shape(2, "title", slide.Title, 457200, 228600, slideWidth-914400, 548640, "rect", "FFFFFF", "FFFFFF", "1F2937", 2800))

	nextID := uint32(3)
	boxes := map[string]Command{}
	for _, command := range slide.Commands {
		if command.Op == "group" {
			boxes[command.ID] = command
			x, y, w, h := bounds(command)
			builder.WriteString(shape(nextID, command.ID, command.Text, x, y, w, h, "rect", colorOr(command.Fill, "EEF2FF"), colorOr(command.Line, "CBD5E1"), colorOr(command.TextColor, "475569"), 950))
			nextID++
		}
	}
	for _, command := range slide.Commands {
		if command.Op == "shape" || command.Op == "text" {
			boxes[command.ID] = command
			x, y, w, h := bounds(command)
			fill := "F8FAFC"
			line := "334155"
			if command.Op == "text" {
				fill = "FFFFFF"
				line = "FFFFFF"
			}
			fill = colorOr(command.Fill, fill)
			line = colorOr(command.Line, line)
			textColor := colorOr(command.TextColor, "111827")
			geometry := "rect"
			if command.Op == "shape" {
				geometry = command.Shape
			}
			if command.Shape == "person" {
				builder.WriteString(person(nextID, command))
				nextID += 3
			} else {
				builder.WriteString(shape(nextID, command.ID, command.Text, x, y, w, h, geometry, fill, line, textColor, 1500))
				nextID++
			}
		}
	}
	for _, command := range slide.Commands {
		if command.Op != "connector" {
			continue
		}
		from := boxes[command.From]
		to := boxes[command.To]
		builder.WriteString(connector(nextID, from, to))
		nextID++
		if command.Label != "" {
			x1, y1 := center(from)
			x2, y2 := center(to)
			builder.WriteString(shape(nextID, command.From+"_"+command.To+"_label", command.Label, min(x1, x2), min(y1, y2)-160000, max(abs(x2-x1), 900000), 220000, "rect", "FFFFFF", "FFFFFF", "475569", 900))
			nextID++
		}
	}
	if len(slide.Notes) > 0 {
		builder.WriteString(shape(nextID, "notes", strings.Join(slide.Notes, "\n"), 457200, slideHeight-914400, slideWidth-914400, 548640, "rect", "F8FAFC", "E2E8F0", "475569", 1000))
	}

	builder.WriteString(`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`)
	return builder.String()
}

func person(id uint32, command Command) string {
	x, y, w, h := bounds(command)
	headSize := min(w, h) / 3
	headX := x + (w-headSize)/2
	headY := y
	bodyY := y + headSize
	bodyH := h - headSize
	bodyW := min(w, bodyH)
	bodyX := x + (w-bodyW)/2
	labelH := h / 4
	labelY := y + h - labelH
	fill := colorOr(command.Fill, "F8FAFC")
	line := colorOr(command.Line, "334155")
	textColor := colorOr(command.TextColor, "111827")
	var builder strings.Builder
	builder.WriteString(shape(id, command.ID+"_head", "", headX, headY, headSize, headSize, "ellipse", fill, line, textColor, 1000))
	builder.WriteString(shape(id+1, command.ID+"_body", "", bodyX, bodyY, bodyW, max(bodyH-labelH/2, 1), "triangle", fill, line, textColor, 1000))
	builder.WriteString(shape(id+2, command.ID, command.Text, x, labelY, w, labelH, "rect", "FFFFFF", "FFFFFF", textColor, 1000))
	return builder.String()
}

func shape(id uint32, name string, text string, x int, y int, w int, h int, geometry string, fill string, line string, textColor string, fontSize int) string {
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="%s"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:ln><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:ln></p:spPr><p:txBody><a:bodyPr wrap="square" anchor="ctr"/><a:lstStyle/><a:p><a:pPr algn="ctr"/><a:r><a:rPr lang="ja-JP" sz="%d"><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:rPr><a:t>%s</a:t></a:r><a:endParaRPr lang="ja-JP" sz="%d"/></a:p></p:txBody></p:sp>`, id, esc(name), x, y, w, h, geometry, fill, line, fontSize, textColor, esc(text), fontSize)
}

func connector(id uint32, from Command, to Command) string {
	x1, y1 := center(from)
	x2, y2 := center(to)
	x := min(x1, x2)
	y := min(y1, y2)
	w := max(abs(x2-x1), 1)
	h := max(abs(y2-y1), 1)
	flipH := ""
	flipV := ""
	if x2 < x1 {
		flipH = ` flipH="1"`
	}
	if y2 < y1 {
		flipV = ` flipV="1"`
	}
	return fmt.Sprintf(`<p:cxnSp><p:nvCxnSpPr><p:cNvPr id="%d" name="arrow%d"/><p:cNvCxnSpPr/><p:nvPr/></p:nvCxnSpPr><p:spPr><a:xfrm%s%s><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="line"><a:avLst/></a:prstGeom><a:ln w="19050"><a:solidFill><a:srgbClr val="334155"/></a:solidFill><a:tailEnd type="triangle"/></a:ln></p:spPr></p:cxnSp>`, id, id, flipH, flipV, x, y, w, h)
}

func bounds(command Command) (int, int, int, int) {
	return int(command.X * slideWidth), int(command.Y * slideHeight), int(command.W * slideWidth), int(command.H * slideHeight)
}

func center(command Command) (int, int) {
	x, y, w, h := bounds(command)
	return x + w/2, y + h/2
}

func colorOr(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return strings.TrimPrefix(value, "#")
}

func esc(value string) string {
	var buffer bytes.Buffer
	xml.EscapeText(&buffer, []byte(value))
	return buffer.String()
}

func contentTypes(slideCount int) string {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/><Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/><Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/><Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/><Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/><Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`)
	for i := 1; i <= slideCount; i++ {
		builder.WriteString(fmt.Sprintf(`<Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`, i))
	}
	builder.WriteString(`</Types>`)
	return builder.String()
}

func rootRels() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/><Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/></Relationships>`
}

func presentationXML(slideCount int) string {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:presentation xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst><p:sldIdLst>`)
	for i := 1; i <= slideCount; i++ {
		builder.WriteString(fmt.Sprintf(`<p:sldId id="%d" r:id="rId%d"/>`, 256+i, i+1))
	}
	builder.WriteString(fmt.Sprintf(`</p:sldIdLst><p:sldSz cx="%d" cy="%d" type="wide"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`, slideWidth, slideHeight))
	return builder.String()
}

func presentationRels(slideCount int) string {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>`)
	for i := 1; i <= slideCount; i++ {
		builder.WriteString(fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`, i+1, i))
	}
	builder.WriteString(`</Relationships>`)
	return builder.String()
}

func slideRels() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/></Relationships>`
}

func slideMasterRels() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="../theme/theme1.xml"/></Relationships>`
}

func slideLayoutRels() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/></Relationships>`
}

func slideMaster() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:sldMaster xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/><p:sldLayoutIdLst><p:sldLayoutId id="1" r:id="rId1"/></p:sldLayoutIdLst><p:txStyles><p:titleStyle/><p:bodyStyle/><p:otherStyle/></p:txStyles></p:sldMaster>`
}

func slideLayout() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" type="blank" preserve="1"><p:cSld name="Blank"><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`
}

func theme() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="diagrok"><a:themeElements><a:clrScheme name="diagrok"><a:dk1><a:srgbClr val="111827"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1><a:dk2><a:srgbClr val="334155"/></a:dk2><a:lt2><a:srgbClr val="F8FAFC"/></a:lt2><a:accent1><a:srgbClr val="2563EB"/></a:accent1><a:accent2><a:srgbClr val="059669"/></a:accent2><a:accent3><a:srgbClr val="DC2626"/></a:accent3><a:accent4><a:srgbClr val="7C3AED"/></a:accent4><a:accent5><a:srgbClr val="EA580C"/></a:accent5><a:accent6><a:srgbClr val="0891B2"/></a:accent6><a:hlink><a:srgbClr val="2563EB"/></a:hlink><a:folHlink><a:srgbClr val="7C3AED"/></a:folHlink></a:clrScheme><a:fontScheme name="diagrok"><a:majorFont><a:latin typeface="Aptos Display"/><a:ea typeface="Yu Gothic"/></a:majorFont><a:minorFont><a:latin typeface="Aptos"/><a:ea typeface="Yu Gothic"/></a:minorFont></a:fontScheme><a:fmtScheme name="diagrok"><a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:fillStyleLst><a:lnStyleLst><a:ln w="6350"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln></a:lnStyleLst><a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst><a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
}

func appProperties() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes"><Application>diagrok</Application></Properties>`
}

func coreProperties() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:creator>diagrok</dc:creator><cp:lastModifiedBy>diagrok</cp:lastModifiedBy></cp:coreProperties>`
}

func min(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a int, b int) int {
	if a > b {
		return a
	}
	return b
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
