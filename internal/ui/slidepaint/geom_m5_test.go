package slidepaint

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestRemainingDrawingMLPresets(t *testing.T) {
	names := strings.Fields(`accentBorderCallout1 accentBorderCallout2 accentBorderCallout3 accentCallout1 accentCallout2 accentCallout3 actionButtonBackPrevious actionButtonBeginning actionButtonBlank actionButtonDocument actionButtonEnd actionButtonForwardNext actionButtonHelp actionButtonHome actionButtonInformation actionButtonMovie actionButtonReturn actionButtonSound bentArrow bentConnector2 bentConnector4 bentConnector5 bentUpArrow borderCallout1 borderCallout2 borderCallout3 callout1 callout2 callout3 chartPlus chartStar chartX circularArrow corner cornerTabs curvedConnector2 curvedConnector4 curvedConnector5 curvedDownArrow curvedLeftArrow curvedRightArrow curvedUpArrow diagStripe doubleWave ellipseRibbon ellipseRibbon2 flowChartAlternateProcess flowChartCollate flowChartConnector flowChartDelay flowChartDisplay flowChartExtract flowChartInputOutput flowChartInternalStorage flowChartMagneticDisk flowChartMagneticDrum flowChartMagneticTape flowChartManualInput flowChartManualOperation flowChartMerge flowChartMultidocument flowChartOfflineStorage flowChartOffpageConnector flowChartOnlineStorage flowChartOr flowChartPredefinedProcess flowChartPreparation flowChartPunchedCard flowChartPunchedTape flowChartSort flowChartSummingJunction flowChartTerminator funnel gear6 gear9 homePlate horizontalScroll irregularSeal1 irregularSeal2 leftBrace leftBracket leftCircularArrow leftRightArrowCallout leftRightCircularArrow leftRightRibbon leftRightUpArrow leftUpArrow mathDivide mathEqual mathMinus mathMultiply mathNotEqual mathPlus noSmoking nonIsoscelesTrapezoid pieWedge plaque plaqueTabs plus quadArrowCallout ribbon ribbon2 rightBrace rightBracket squareTabs swooshArrow teardrop upDownArrowCallout uturnArrow verticalScroll wave`)
	supported := SupportedPresets()
	rect := PresetPath("rect", 137, 89, nil)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			if !slices.Contains(supported, name) {
				t.Fatalf("%s falls back to a rectangle", name)
			}
			path := PresetPath(name, 137, 89, nil)
			if len(path) < 2 || (name != "actionButtonBlank" && reflect.DeepEqual(path, rect)) {
				t.Fatalf("expected the preset's own path, got %v", path)
			}
			for _, op := range path {
				for _, v := range []float64{op.X, op.Y, op.X1, op.Y1, op.X2, op.Y2} {
					if math.IsNaN(v) || math.IsInf(v, 0) {
						t.Fatalf("non-finite coordinate in %v", op)
					}
				}
			}
		})
	}
}
