package pptx

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestWriteCreatesPPTXPackage(t *testing.T) {
	drawing := Drawing{
		Slides: []Slide{
			{
				Title: "Lifecycle",
				Commands: []Command{
					{Op: "shape", Shape: "rect", ID: "a", Text: "A", X: 0.1, Y: 0.2, W: 0.2, H: 0.1},
					{Op: "shape", Shape: "can", ID: "b", Text: "B", X: 0.5, Y: 0.2, W: 0.2, H: 0.1, Fill: "#1E88E5", Line: "#0F172A", TextColor: "#FFFFFF"},
					{Op: "shape", Shape: "person", ID: "c", Text: "C", X: 0.3, Y: 0.45, W: 0.12, H: 0.22},
					{Op: "shape", Shape: "roundRect", ID: "d", Text: "D", X: 0.65, Y: 0.45, W: 0.18, H: 0.1},
					{Op: "connector", From: "a", To: "b", Label: "next"},
				},
			},
		},
	}

	var output bytes.Buffer
	if err := Write(&output, drawing); err != nil {
		t.Fatal(err)
	}

	reader, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]bool{}
	for _, file := range reader.File {
		files[file.Name] = true
	}
	for _, expected := range []string{
		"[Content_Types].xml",
		"_rels/.rels",
		"ppt/presentation.xml",
		"ppt/slides/slide1.xml",
		"ppt/slides/_rels/slide1.xml.rels",
	} {
		if !files[expected] {
			t.Fatalf("missing %s", expected)
		}
	}

	slideFile, err := reader.Open("ppt/slides/slide1.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer slideFile.Close()
	slideData := new(bytes.Buffer)
	if _, err := slideData.ReadFrom(slideFile); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(slideData.Bytes(), []byte(`val="1E88E5"`)) {
		t.Fatalf("slide XML does not contain fill color:\n%s", slideData.String())
	}
	if !bytes.Contains(slideData.Bytes(), []byte(`prst="roundRect"`)) {
		t.Fatalf("slide XML does not contain roundRect:\n%s", slideData.String())
	}
	if !bytes.Contains(slideData.Bytes(), []byte(`algn="ctr"`)) {
		t.Fatalf("slide XML does not contain centered paragraph alignment:\n%s", slideData.String())
	}
	if !bytes.Contains(slideData.Bytes(), []byte(`<a:tailEnd type="triangle"/>`)) {
		t.Fatalf("slide XML does not contain connector arrow at the target end:\n%s", slideData.String())
	}
	if bytes.Contains(slideData.Bytes(), []byte(`<a:headEnd type="triangle"/>`)) {
		t.Fatalf("slide XML contains connector arrow at the source end:\n%s", slideData.String())
	}
}
