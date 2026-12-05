// Command hello: trivial Fyne window, build + baseline probe. Auto-exits.
package main

import (
	"fmt"
	"os"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/widget"
)

func main() {
	a := app.NewWithID("dev.localdev.hello")
	w := a.NewWindow("hello")
	w.SetContent(widget.NewLabel("localdev spike hello"))
	w.Resize(fyne.NewSize(300, 120))
	w.Show()
	time.Sleep(2 * time.Second)
	fmt.Println("HELLO_OK")
	os.Exit(0)
}
