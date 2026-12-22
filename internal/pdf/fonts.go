package pdf

import (
	_ "embed"
	"fmt"

	"github.com/signintech/gopdf"
)

const (
	fontRegular = "sans"
	fontBold    = "sans-bold"
)

//go:embed fonts/LiberationSans-Regular.ttf
var liberationRegularTTF []byte

//go:embed fonts/LiberationSans-Bold.ttf
var liberationBoldTTF []byte

// registerFonts embeds the read-only Liberation Sans Regular and Bold byte slices
// into each GoPdf instance so concurrent renders never share mutable font state.
func registerFonts(gp *gopdf.GoPdf) error {
	if err := gp.AddTTFFontData(fontRegular, liberationRegularTTF); err != nil {
		return fmt.Errorf("register regular font: %w", err)
	}
	if err := gp.AddTTFFontData(fontBold, liberationBoldTTF); err != nil {
		return fmt.Errorf("register bold font: %w", err)
	}
	return nil
}
