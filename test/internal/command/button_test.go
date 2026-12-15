package command_test

import (
	"gowa/internal/command/button"
	"strings"
	"testing"
)

func TestBuildInteractiveMessage(t *testing.T) {
	msg, err := button.BuildInteractiveMessage("body", "footer", []button.NativeFlowButton{
		{Name: "quick_reply", Params: map[string]any{"display_text": "Ping", "id": ".ping"}},
		{Name: "single_select", Params: map[string]any{"title": "Pilih"}},
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	interactive := msg.GetInteractiveMessage()
	if interactive == nil {
		t.Fatal("interactiveMessage kosong")
	}
	if interactive.GetHeader() != nil {
		t.Fatal("header harus kosong")
	}
	if interactive.GetBody().GetText() != "body" || interactive.GetFooter().GetText() != "footer" {
		t.Fatal("body/footer tidak sesuai")
	}
	nf := interactive.GetNativeFlowMessage()
	if nf == nil || nf.GetMessageVersion() != 1 {
		t.Fatal("native flow messageVersion harus 1")
	}
	if len(nf.GetButtons()) != 2 {
		t.Fatalf("buttons = %d, mau 2", len(nf.GetButtons()))
	}
	if !strings.Contains(nf.GetButtons()[0].GetButtonParamsJSON(), ".ping") {
		t.Fatal("params quick_reply tidak berisi id")
	}
}

func TestNativeFlowBizNode(t *testing.T) {
	nodes := button.NativeFlowBizNode()
	if len(nodes) != 1 || nodes[0].Tag != "biz" {
		t.Fatal("node biz tidak ada")
	}
	interactive := nodes[0].GetChildren()[0]
	if interactive.Tag != "interactive" || interactive.Attrs["type"] != "native_flow" {
		t.Fatal("node interactive native_flow tidak sesuai")
	}
	flow := interactive.GetChildren()[0]
	if flow.Tag != "native_flow" || flow.Attrs["name"] != "mixed" {
		t.Fatal("node native_flow mixed tidak sesuai")
	}
}
