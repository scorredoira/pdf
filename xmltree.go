package pdf

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// The document's source is read into a small tree: elements with their attributes, and the
// text between them. Comments, directives and processing instructions are dropped.

type xmlToken interface{}

type xmlCharData struct {
	Data string
}

type xmlAttr struct {
	Space string
	Key   string
	Value string
}

type xmlElement struct {
	Space string
	Tag   string
	Attr  []xmlAttr
	Child []xmlToken
}

func newXMLElement(tag string) *xmlElement {
	return &xmlElement{Tag: tag}
}

// readXML reads a document and answers its root element.
func readXML(source string) (*xmlElement, error) {
	dec := xml.NewDecoder(strings.NewReader(source))
	dec.Strict = true
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		return input, nil
	}

	top := &xmlElement{}
	stack := []*xmlElement{top}
	for {
		t, err := dec.RawToken()
		if err == io.EOF {
			if len(stack) != 1 {
				return nil, errors.New("invalid XML: an element is not closed")
			}
			break
		}
		if err != nil {
			return nil, err
		}
		parent := stack[len(stack)-1]
		switch t := t.(type) {
		case xml.StartElement:
			el := &xmlElement{Space: t.Name.Space, Tag: t.Name.Local}
			for _, a := range t.Attr {
				el.setAttr(a.Name.Space, a.Name.Local, a.Value)
			}
			parent.Child = append(parent.Child, el)
			stack = append(stack, el)
		case xml.EndElement:
			if len(stack) == 1 || parent.Tag != t.Name.Local || parent.Space != t.Name.Space {
				return nil, errors.New("invalid XML: </" + t.Name.Local + "> closes no open element")
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) == 1 {
				continue
			}
			parent.Child = append(parent.Child, &xmlCharData{Data: string(t)})
		}
	}

	for _, t := range top.Child {
		el, ok := t.(*xmlElement)
		if ok {
			return el, nil
		}
	}
	return nil, nil
}

// setAttr adds an attribute; a repeated one keeps its last value.
func (e *xmlElement) setAttr(space, key, value string) {
	for i, a := range e.Attr {
		if a.Space == space && a.Key == key {
			e.Attr[i].Value = value
			return
		}
	}
	e.Attr = append(e.Attr, xmlAttr{Space: space, Key: key, Value: value})
}

// SelectAttrValue is the value of the attribute key ("space:key" or "key", which matches any
// space), or dflt when the element has none.
func (e *xmlElement) SelectAttrValue(key, dflt string) string {
	space := ""
	colon := strings.IndexByte(key, ':')
	if colon != -1 {
		space = key[:colon]
		key = key[colon+1:]
	}
	for _, a := range e.Attr {
		if (space == "" || space == a.Space) && a.Key == key {
			return a.Value
		}
	}
	return dflt
}

// ChildElements are the elements among the element's children.
func (e *xmlElement) ChildElements() []*xmlElement {
	var elements []*xmlElement
	for _, t := range e.Child {
		el, ok := t.(*xmlElement)
		if ok {
			elements = append(elements, el)
		}
	}
	return elements
}

// Text is the text right after the element's opening tag, up to its first child element.
func (e *xmlElement) Text() string {
	text := ""
	for _, t := range e.Child {
		cd, ok := t.(*xmlCharData)
		if !ok {
			break
		}
		text += cd.Data
	}
	return text
}

// CreateElement adds a new child element named tag and answers it.
func (e *xmlElement) CreateElement(tag string) *xmlElement {
	el := newXMLElement(tag)
	e.Child = append(e.Child, el)
	return el
}

// AddChild adds t as the element's last child.
func (e *xmlElement) AddChild(t xmlToken) {
	e.Child = append(e.Child, t)
}
