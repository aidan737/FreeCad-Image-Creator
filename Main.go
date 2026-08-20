package main

import (
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/atotto/clipboard"
	gui "github.com/gen2brain/raylib-go/raygui"
	rl "github.com/gen2brain/raylib-go/raylib"
)


type Segment struct {
	P1 Point_struct
	P2 Point_struct
}
var Outline_Segments_globle []Segment
// IsBackground reports whether the pixel at (x, y) is background-colored.
func IsBackground(img image.Image, x, y int, threshold uint8) bool {
	if img == nil {
		return true
	}

	bounds := img.Bounds()

	// Check if point is within bounds
	if x < bounds.Min.X || x >= bounds.Max.X || y < bounds.Min.Y || y >= bounds.Max.Y {
		
		return true
	}

	// Get color at pixel
	_, _, _, a := img.At(x, y).RGBA()
	// RGBA returns values in range [0, 65535], convert to [0, 255]

	aVal := uint8(a >> 8)

	// Transparent pixels count as background regardless of their RGB values.
	return aVal == 0 
}
type Point_struct struct {
	x int
	y  int
}
var Outline_Points []Point_struct




func Marching_outline(img image.Image, threshold uint8){
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	
	// Use a map to avoid duplicate points completely
	pointMap := make(map[Point_struct]bool)

	for x := 1; x < width-1; x++ {
		for y := 1; y < height-1; y++ {
			// If current pixel is FOREGROUND
			if !IsBackground(img, x, y, threshold) {
				// Check if ANY of its 4 cardinal neighbors is BACKGROUND
				isBoundary := IsBackground(img, x+1, y, threshold) ||
					IsBackground(img, x-1, y, threshold) ||
					IsBackground(img, x, y+1, threshold) ||
					IsBackground(img, x, y-1, threshold)

				if isBoundary {
					pointMap[Point_struct{x: x, y: y}] = true
				}
			}
		}
	}

	// Convert map back to slice
	var uniquePoints []Point_struct
	for p := range pointMap {
		uniquePoints = append(uniquePoints, p)
	}

	Outline_Points=ThinPoints(uniquePoints)

}
func ThinPoints(points []Point_struct) []Point_struct {
	pointSet := make(map[Point_struct]bool)
	for _, p := range points {
		pointSet[p] = true
	}

	// Direction offsets for 8 neighbors in clock-wise order
	dirs := []Point_struct{
		{0, -1}, {1, -1}, {1, 0}, {1, 1},
		{0, 1}, {-1, 1}, {-1, 0}, {-1, -1},
	}

	hasChanged := true
	for hasChanged {
		hasChanged = false
		var toRemove []Point_struct

		for p := range pointSet {
			// Count active neighbors
			neighbors := 0
			for _, d := range dirs {
				if pointSet[Point_struct{x: p.x + d.x, y: p.y + d.y}] {
					neighbors++
				}
			}

			// If a point has more than 2 neighbors, it's a junction/corner pixel that can be pruned
			if neighbors > 2 {
				toRemove = append(toRemove, p)
			}
		}

		for _, p := range toRemove {
			delete(pointSet, p)
			hasChanged = true
		}
	}

	var thinned []Point_struct
	for p := range pointSet {
		thinned = append(thinned, p)
	}
	return thinned
}
func HasPoint(points []Point_struct, target Point_struct) bool {
	for _, p := range points {
		if p == target {
			return true
		}
	}
	return false
}
func FindPointIndex(points []Point_struct, target Point_struct) int {
	for i, p := range points {
		if p == target {
			return i
		}
	}
	return 0
}
func RemoveAtIndex(points []Point_struct, index int) []Point_struct {
	// Guard against out-of-bounds indices
	if index < 0 || index >= len(points) {
		return points
	}
	// Append elements after 'index' to the elements before 'index'
	return append(points[:index], points[index+1:]...)
}
func outlineSegments(points []Point_struct, maxGapDistance float64) []Segment {
	if len(points) == 0 {
		return nil
	}

	// Helper function for Euclidean distance between two points
	dist := func(p1, p2 Point_struct) float64 {
		dx := float64(p1.x - p2.x)
		dy := float64(p1.y - p2.y)
		return math.Sqrt(dx*dx + dy*dy)
	}

	// Keep track of visited points to prevent loops/crossing back over
	visited := make(map[Point_struct]bool)
	var segments []Segment

	for len(visited) < len(points) {
		// 1. Pick the first unvisited point to start a new loop/chain
		var start Point_struct
		foundStart := false
		for _, p := range points {
			if !visited[p] {
				start = p
				foundStart = true
				break
			}
		}

		if !foundStart {
			break
		}

		curr := start
		visited[curr] = true

		for {
			var nearest Point_struct
			minDist := math.MaxFloat64
			foundNearest := false

			// 2. Search for the SHORTEST line to an unvisited point
			for _, p := range points {
				if visited[p] {
					continue
				}

				d := dist(curr, p)
				if d < minDist && d <= maxGapDistance {
					minDist = d
					nearest = p
					foundNearest = true
				}
			}

			// 3. Connect to nearest point if found
			if foundNearest {
				segments = append(segments, Segment{P1: curr, P2: nearest})
				visited[nearest] = true
				curr = nearest
			} else {
				// 4. No more unvisited points nearby. Check if we can close the loop back to start!
				if curr != start {
					dToStart := dist(curr, start)
					if dToStart <= maxGapDistance {
						segments = append(segments, Segment{P1: curr, P2: start})
					}
				}
				break // End of current loop/chain
			}
		}
	}

	return segments
}

func main() {
	screenWidth := int32(1150)
	screenHeight := int32(700)
	rl.InitWindow(screenWidth, screenHeight, "CNC Marching Squares SVG Converter")
	defer rl.CloseWindow()
	rl.SetTargetFPS(60)

	// State variables
	var srcImg image.Image
	var texture rl.Texture2D
	var threshold float32 = 10.0
	var gridStep float32 = 3.0        // Additional parameter: controls simplification & smoothness
	var targetWidthMM float32 = 60.0 // Default 100mm target width
	var calculatedHeightMM float32 = 0.0
	var statusMsg string = "Drag & Drop a PNG image into the window"
	var imageLoaded bool = false

	defer func() {
		if texture.ID > 0 {
			rl.UnloadTexture(texture)
		}
	}()

	for !rl.WindowShouldClose() {
		// --- 1. HANDLE DRAG AND DROP FILE ---
		if rl.IsFileDropped() {
			droppedFiles := rl.LoadDroppedFiles()
			if len(droppedFiles) > 0 {
				filePath := droppedFiles[0]
				if filepath.Ext(filePath) == ".png" {
					f, err := os.Open(filePath)
					if err == nil {
						img, _, err := image.Decode(f)
						f.Close()
						if err == nil {
							srcImg = img
							imageLoaded = true
							statusMsg = fmt.Sprintf("Loaded: %s (%dx%d px)", filepath.Base(filePath), img.Bounds().Dx(), img.Bounds().Dy())

							// Upload preview texture
							if texture.ID > 0 {
								rl.UnloadTexture(texture)
								Outline_Points = nil
								Outline_Segments_globle = nil
							}
							rlImg := rl.NewImageFromImage(srcImg)
							texture = rl.LoadTextureFromImage(rlImg)
							rl.UnloadImage(rlImg)
						}
					}
				} else {
					statusMsg = "Error: Please drop a .png file"
				}
			}
			rl.UnloadDroppedFiles()
		}

		// --- 2. CALCULATE ASPECT RATIO & SCALED HEIGHT ---
		if imageLoaded && srcImg != nil {
			bounds := srcImg.Bounds()
			aspect := float32(bounds.Dy()) / float32(bounds.Dx())
			calculatedHeightMM = targetWidthMM * aspect
		}

		// --- 3. DRAW UI ---
		rl.BeginDrawing()
		rl.ClearBackground(rl.NewColor(245, 245, 245, 255))

		// Left Control Panel
		rl.DrawRectangle(0, 0, 320, screenHeight, rl.NewColor(230, 230, 230, 255))
		rl.DrawLine(320, 0, 320, screenHeight, rl.DarkGray)

		gui.Label(rl.NewRectangle(20, 15, 280, 25), "Marching Squares SVG Generator")

		// Threshold Control
		gui.Label(rl.NewRectangle(20, 50, 280, 20), fmt.Sprintf("Linesearch Threshold: %d", int32(threshold)))
		gui.Slider(rl.NewRectangle(20, 75, 280, 20), "0", "20", &threshold, 0, 20)

		// Grid Step / Simplification Parameter
		gui.Label(rl.NewRectangle(20, 115, 280, 20), fmt.Sprintf("Grid Step (Simplification): %d px", int32(gridStep)))
		gui.Slider(rl.NewRectangle(20, 140, 280, 20), "1px", "5px", &gridStep, 1, 5)

		// Dimension Controls (In mm for FreeCAD)
		gui.Label(rl.NewRectangle(20, 185, 280, 20), fmt.Sprintf("Target X Width: %.2f mm", targetWidthMM))
		gui.Slider(rl.NewRectangle(20, 210, 280, 20), "10mm", "500mm", &targetWidthMM, 10, 500)

		// Height Display Readout
		rl.DrawRectangle(20, 250, 280, 40, rl.White)
		rl.DrawRectangleLines(20, 250, 280, 40, rl.LightGray)
		gui.Label(rl.NewRectangle(30, 260, 260, 20), fmt.Sprintf("Calculated Y Height: %.2f mm", calculatedHeightMM))

		// Export Button
		if imageLoaded {
			if gui.Button(rl.NewRectangle(20, 310, 280, 40), "Generate SVG Path") {	
				Marching_outline(srcImg, 240)
				statusMsg = "Path generated"	
			}
			if gui.Button(rl.NewRectangle(20, 380, 280, 40), "Export FreeCAD ") {
					Outline_Segments_globle = outlineSegments(Outline_Points,float64(threshold))
					ProcessAndCopyToFreeCAD( Outline_Segments_globle,float64(targetWidthMM), float64(gridStep/10))
						statusMsg = "Copied to Clipboard. Open python console and paste"	
			}
		}
		
		// Status Bar
		gui.Label(rl.NewRectangle(20, float32(screenHeight-35), 280, 30), statusMsg)

		// --- 4. RIGHT PREVIEW PANEL & LIVE MAGIC WAND OVERLAY ---
		if texture.ID > 0 {
			previewX := float32(350)
			previewY := float32(20)
			maxW := float32(760)
			maxH := float32(650)

			scale := maxW / float32(texture.Width)
			if float32(texture.Height)*scale > maxH {
				scale = maxH / float32(texture.Height)
			}

			destRect := rl.NewRectangle(previewX, previewY, float32(texture.Width)*scale, float32(texture.Height)*scale)
			rl.DrawTexturePro(texture, rl.NewRectangle(0, 0, float32(texture.Width), float32(texture.Height)), destRect, rl.Vector2{}, 0, rl.White)
			rl.DrawRectangleLinesEx(destRect, 1, rl.Gray)

			// Draw the connected outline segments over the scaled image preview.
					for _, point := range Outline_Points {
				dotX := destRect.X + float32(point.x)*scale
				dotY := destRect.Y + float32(point.y)*scale
				rl.DrawCircle(int32(dotX), int32(dotY), 1, rl.Red)
			}
			for _, segment := range Outline_Segments_globle {
				p1X := destRect.X + float32(segment.P1.x)*scale
				p1Y := destRect.Y + float32(segment.P1.y)*scale
				p2X := destRect.X + float32(segment.P2.x)*scale
				p2Y := destRect.Y + float32(segment.P2.y)*scale
				rl.DrawLine(int32(p1X), int32(p1Y), int32(p2X), int32(p2Y), rl.Green)
			}
			
		} else {
			rl.DrawText("Drop PNG Image Here", 600, 330, 20, rl.LightGray)
		}

		rl.EndDrawing()
	}
}
/*
//code that saves to svg (currently not in use)
func SaveOutlineAsSVG(filename string, outline []Point_struct) error {
	if len(outline) == 0 {
		return fmt.Errorf("outline points list is empty")
	}

	segments := outlineSegments(outline, 10)
	if len(segments) == 0 {
		return fmt.Errorf("outline has no connected segments")
	}

	// 1. Calculate bounding box across all segment points
	minX, minY := math.MaxInt, math.MaxInt
	maxX, maxY := math.MinInt, math.MinInt

	for _, seg := range segments {
		for _, point := range []Point_struct{seg.P1, seg.P2} {
			if point.x < minX { minX = point.x }
			if point.y < minY { minY = point.y }
			if point.x > maxX { maxX = point.x }
			if point.y > maxY { maxY = point.y }
		}
	}

	// 2. Stitch individual line segments into long continuous point chains
	chains := stitchSegmentsToChains(segments)

	// 3. Build long <path> strings using M (move to), L (line to), and Z (close loop)
	var pathStrings []string
	for _, chain := range chains {
		if len(chain) < 2 {
			continue
		}

		var pathBuilder strings.Builder
		pathBuilder.WriteString(fmt.Sprintf("M %d %d", chain[0].x, chain[0].y))

		for i := 1; i < len(chain); i++ {
			pathBuilder.WriteString(fmt.Sprintf(" L %d %d", chain[i].x, chain[i].y))
		}

		// Close path if the chain loops back to its starting point
		if chain[0] == chain[len(chain)-1] {
			pathBuilder.WriteString(" Z")
		}

		pathStrings = append(pathStrings, fmt.Sprintf("  <path d=\"%s\" fill=\"none\" stroke=\"black\" stroke-width=\"1.5\" stroke-linejoin=\"round\" stroke-linecap=\"round\" />", pathBuilder.String()))
	}

	// 4. Set up ViewBox with 20px padding
	padding := 20
	viewX := minX - padding
	viewY := minY - padding
	viewWidth := (maxX - minX) + (padding * 2)
	viewHeight := (maxY - minY) + (padding * 2)

	svgContent := fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="%d %d %d %d" width="100%%" height="100%%">
%s
</svg>`,
		viewX, viewY, viewWidth, viewHeight, strings.Join(pathStrings, "\n"),
	)

	return os.WriteFile(filename, []byte(svgContent), 0644)
}

// Helper: Connects touching Segment endpoints into continuous sequences of points
func stitchSegmentsToChains(segments []Segment) [][]Point_struct {
	used := make([]bool, len(segments))
	var chains [][]Point_struct

	for i := 0; i < len(segments); i++ {
		if used[i] {
			continue
		}

		chain := []Point_struct{segments[i].P1, segments[i].P2}
		used[i] = true

		extended := true
		for extended {
			extended = false
			head := chain[0]
			tail := chain[len(chain)-1]

			for j := 0; j < len(segments); j++ {
				if used[j] {
					continue
				}

				seg := segments[j]
				if seg.P1 == tail {
					chain = append(chain, seg.P2)
					used[j] = true
					extended = true
				} else if seg.P2 == tail {
					chain = append(chain, seg.P1)
					used[j] = true
					extended = true
				} else if seg.P2 == head {
					chain = append([]Point_struct{seg.P1}, chain...)
					used[j] = true
					extended = true
				} else if seg.P1 == head {
					chain = append([]Point_struct{seg.P2}, chain...)
					used[j] = true
					extended = true
				}
			}
		}
		chains = append(chains, chain)
	}

	return chains
}
*/


// FloatPoint represents high-precision 2D coordinates for vector scaling
type FloatPoint struct {
	X, Y float64
}


func StitchExactPoints(segments []Segment) [][]Point_struct {
	if len(segments) == 0 {
		return nil
	}

	used := make([]bool, len(segments))
	var chains [][]Point_struct

	for i := 0; i < len(segments); i++ {
		if used[i] {
			continue
		}

		chain := []Point_struct{segments[i].P1, segments[i].P2}
		used[i] = true

		extended := true
		for extended {
			extended = false
			head := chain[0]
			tail := chain[len(chain)-1]

			for j := 0; j < len(segments); j++ {
				if used[j] {
					continue
				}

				seg := segments[j]

				// Exact integer point equality checks
				if seg.P1 == tail {
					chain = append(chain, seg.P2)
					used[j] = true
					extended = true
				} else if seg.P2 == tail {
					chain = append(chain, seg.P1)
					used[j] = true
					extended = true
				} else if seg.P2 == head {
					chain = append([]Point_struct{seg.P1}, chain...)
					used[j] = true
					extended = true
				} else if seg.P1 == head {
					chain = append([]Point_struct{seg.P2}, chain...)
					used[j] = true
					extended = true
				}
			}
		}
		chains = append(chains, chain)
	}

	return chains
}

// Ramer-Douglas-Peucker Simplifier
func RDPSimplify(points []FloatPoint, epsilon float64) []FloatPoint {
	if len(points) < 3 {
		return points
	}

	dmax := 0.0
	index := 0
	end := len(points) - 1

	for i := 1; i < end; i++ {
		// Perpendicular distance calculation
		dx := points[end].X - points[0].X
		dy := points[end].Y - points[0].Y
		var d float64
		if dx == 0 && dy == 0 {
			d = math.Hypot(points[i].X-points[0].X, points[i].Y-points[0].Y)
		} else {
			num := math.Abs(dy*points[i].X - dx*points[i].Y + points[end].X*points[0].Y - points[end].Y*points[0].X)
			d = num / math.Sqrt(dx*dx+dy*dy)
		}

		if d > dmax {
			index = i
			dmax = d
		}
	}

	if dmax > epsilon {
		rec1 := RDPSimplify(points[:index+1], epsilon)
		rec2 := RDPSimplify(points[index:], epsilon)
		return append(rec1[:len(rec1)-1], rec2...)
	}

	return []FloatPoint{points[0], points[end]}
}

// Main function doing all processing in Go
func ProcessAndCopyToFreeCAD(segments []Segment, targetWidthMM float64, rdpEpsilon float64) error {
	if len(segments) == 0 {
		return fmt.Errorf("no segments provided")
	}

	// 1. Stitch segments into ordered chains
	rawChains := StitchExactPoints(segments)

	// 2. Calculate scaling bounds
	minX, minY := math.MaxInt, math.MaxInt
	maxX, maxY := math.MinInt, math.MinInt

	for _, chain := range rawChains {
		for _, p := range chain {
			if p.x < minX { minX = p.x }
			if p.y < minY { minY = p.y }
			if p.x > maxX { maxX = p.x }
			if p.y > maxY { maxY = p.y }
		}
	}

	origWidth := float64(maxX - minX)
	if origWidth == 0 {
		return fmt.Errorf("original width is zero")
	}

	scale := targetWidthMM / origWidth

	// 3. Build Python code
	var pyCode strings.Builder
	pyCode.WriteString("import FreeCAD as App, Part, Sketcher\n")
	pyCode.WriteString("doc = App.ActiveDocument or App.newDocument('OutlineDoc')\n")
	pyCode.WriteString("sketch = doc.ActiveObject if (doc.ActiveObject and hasattr(doc.ActiveObject, 'addGeometry')) else doc.addObject('Sketcher::SketchObject', 'OutlineSketch')\n\n")

	pyCode.WriteString("geo = []\n")
	pyCode.WriteString("constraints = []\n\n")

	// Store points per segment to do exact coordinate checks in Python
	pyCode.WriteString("lines_data = [\n")

	for _, chain := range rawChains {
		scaled := make([]FloatPoint, len(chain))
		for i, p := range chain {
			scaled[i] = FloatPoint{
				X: float64(p.x-minX) * scale,
				Y: -float64(p.y-minY) * scale,
			}
		}

		cleanChain := RDPSimplify(scaled, rdpEpsilon)
		if len(cleanChain) < 2 {
			continue
		}

		for i := 0; i < len(cleanChain)-1; i++ {
			p1, p2 := cleanChain[i], cleanChain[i+1]
			if p1.X != p2.X || p1.Y != p2.Y { // Skip zero-length lines
				pyCode.WriteString(fmt.Sprintf("    (App.Vector(%.4f, %.4f, 0), App.Vector(%.4f, %.4f, 0)),\n", p1.X, p1.Y, p2.X, p2.Y))
			}
		}
	}
	pyCode.WriteString("]\n\n")

	// Python execution block with endpoint verification check
	pyCode.WriteString(`
# Append line geometry
start_idx = len(sketch.Geometry)
for p1, p2 in lines_data:
    geo.append(Part.LineSegment(p1, p2))

sketch.addGeometry(geo, False)

# Constrain line i with line i+1 ONLY if line i's end matches line i+1's start
for i in range(len(lines_data) - 1):
    p2_current = lines_data[i][1]      # End point of current line
    p1_next = lines_data[i + 1][0]     # Start point of next line

    # Check if next point actually matches
    if p2_current.isEqual(p1_next, 0.0001):
        # Sketcher.Constraint('Coincident', LineIndexA, VertexA, LineIndexB, VertexB)
        # Vertex 2 = End Point, Vertex 1 = Start Point
        constraints.append(Sketcher.Constraint('Coincident', start_idx + i, 2, start_idx + i + 1, 1))

# Check for closed loop on the whole sketch
if len(lines_data) > 2:
    if lines_data[-1][1].isEqual(lines_data[0][0], 0.0001):
        constraints.append(Sketcher.Constraint('Coincident', start_idx + len(lines_data) - 1, 2, start_idx, 1))

if constraints:
    sketch.addConstraint(constraints)

doc.recompute()
`)

	return clipboard.WriteAll(pyCode.String())
}