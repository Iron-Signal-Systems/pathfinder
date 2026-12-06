package observationv6
import(
 "io"
 wire "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)
const MaxArchiveRecordBytes=wire.MaxArchiveRecordBytes
type ConversionStats=wire.ConversionStats
func ConvertArchive(input io.Reader,output io.Writer)(ConversionStats,error){return wire.ConvertArchive(input,output)}
