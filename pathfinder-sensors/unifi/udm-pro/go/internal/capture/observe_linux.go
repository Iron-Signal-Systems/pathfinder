//go:build linux

package capture

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/decode"
	"github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/interfaces"
	"github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observation"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/storage"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/observationv6"
)

const (
	packetStatistics       = 6
	solPacket              = 263
	statisticsPollInterval = 5 * time.Second
)

// The managed store implements this typed boundary; stdout and other raw
// writers retain the ordinary encoding path.
type nativeObservationWriter interface{
 WriteNativeObservation(*v6.Record,time.Time,[]byte)([]byte,error)
}
type nativeObservationGroupWriter interface{
 WriteNativeObservations([]v6.Record,[]time.Time,[]byte,int)([]byte,int,int,error)
}
const nativeGroupRecords=64 // matches the bounded managed writer contract
type capturedObservation struct {
	Observation *observation.Observation
 Native v6.Record
 At time.Time
}

type tpacketStats struct {
	Packets uint32
	Drops   uint32
}

// Observe captures Ethernet frames from the requested interfaces, extracts
// metadata, writes one JSON observation per line, and discards packet contents.
func Observe(parent context.Context, options Options) error {
	encode, err := observationAppendEncoder(options.ObservationSchema)
 native := options.ObservationSchema==v6.Version
	if err != nil { return err }
	if len(options.Interfaces) == 0 {
		return fmt.Errorf("at least one --interface is required")
	}
	if options.Output == nil {
		options.Output = os.Stdout
	}
	if options.Count < 0 {
		return fmt.Errorf("count must be zero or greater")
	}
	if options.Metrics == nil {
		options.Metrics = NewMetrics(options.Interfaces)
	}
	if options.ObservationQueue <= 0 {
		options.ObservationQueue = 8192
	}
	if options.SocketBufferBytes <= 0 {
		options.SocketBufferBytes = 8 * 1024 * 1024
	}
	options.Metrics.configureObservationQueue(options.ObservationQueue)

	discovered, err := interfaces.Discover()
	if err != nil {
		return fmt.Errorf("discover interfaces: %w", err)
	}

	byName := make(map[string]interfaces.Interface, len(discovered))
	for _, networkInterface := range discovered {
		byName[networkInterface.Name] = networkInterface
	}

	selected := make([]interfaces.Interface, 0, len(options.Interfaces))
	seen := make(map[string]struct{}, len(options.Interfaces))
	for _, name := range options.Interfaces {
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		seen[name] = struct{}{}

		networkInterface, ok := byName[name]
		if !ok {
			return fmt.Errorf("interface %q not found", name)
		}
		selected = append(selected, networkInterface)
	}

	sensorID, err := os.Hostname()
	if err != nil || sensorID == "" {
		sensorID = observation.ValueNotKnown
	}

	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	observations := make(chan capturedObservation, options.ObservationQueue)
 options.Metrics.setQueueDepth(func()int{return len(observations)})
 defer options.Metrics.setQueueDepth(nil)
	errorsCh := make(chan error, len(selected))

	var captureWG sync.WaitGroup
	for _, networkInterface := range selected {
		networkInterface := networkInterface
		captureWG.Add(1)
		go func() {
			defer captureWG.Done()
			captureInterface(
				ctx,
				networkInterface,
				byName,
				sensorID,
				options.Metrics,
				options.SocketBufferBytes,
                native,
				observations,
				errorsCh,
			)
		}()
	}

	go func() {
		captureWG.Wait()
		close(observations)
	}()

	count := 0
	parentDone := parent.Done()
	writeEnabled := true
	var resultErr error
	var encodeBuffer []byte
 nativeOutput,_:=options.Output.(nativeObservationWriter)
 groupedOutput,_:=options.Output.(nativeObservationGroupWriter)
 var groupedRecords [nativeGroupRecords]v6.Record
 var groupedTimes [nativeGroupRecords]time.Time

	for {
		select {
		case <-parentDone:
			parentDone = nil
			cancel()

		case err := <-errorsCh:
			if err != nil && resultErr == nil {
				resultErr = err
			}
			cancel()

		case captured, ok := <-observations:
			if !ok {
				if resultErr != nil {
					return resultErr
				}
				if err := parent.Err(); err != nil && !errors.Is(err, context.Canceled) {
					return err
				}
				return nil
			}

			if !writeEnabled {
				options.Metrics.addDiscarded()
				continue
			}

            // Drain only already queued records; no timer, new channel
            // or waiting for a full group. Finite Count retains exact limits.
            if native&&groupedOutput!=nil&&options.ObservationWriteBytes>0&&options.Count==0{
                groupedRecords[0]=captured.Native;groupedTimes[0]=captured.At
                size:=1
                drain:
                for size<nativeGroupRecords{
                    select{
                    case next,open:=<-observations:
                        if !open{break drain}
                        groupedRecords[size]=next.Native;groupedTimes[size]=next.At;size++
                    default:break drain
                    }
                }
                started:=time.Now()
                var written,expired int
                var groupErr error
                encodeBuffer,written,expired,groupErr=groupedOutput.WriteNativeObservations(groupedRecords[:size],groupedTimes[:size],encodeBuffer,options.ObservationWriteBytes)
                clear(groupedRecords[:size])
                if written>0{options.Metrics.addWrittenCount(written,time.Since(started));count+=written}
                for i:=0;i<expired;i++{options.Metrics.addWriteFailure();options.Metrics.addDiscarded()}
                if groupErr!=nil||written+expired!=size{
                    if groupErr==nil{groupErr=fmt.Errorf("incomplete grouped write accounting")}
                    options.Metrics.addWriteFailure()
                    resultErr=fmt.Errorf("write observation group: %w",groupErr);writeEnabled=false;cancel()
                    for i:=written+expired;i<size;i++{options.Metrics.addDiscarded()}
                }
                continue
            }
            writeStarted:=time.Now()
            var writeErr error
            if native&&nativeOutput!=nil{
                encodeBuffer,writeErr=nativeOutput.WriteNativeObservation(&captured.Native,captured.At,encodeBuffer)
            }else{
                var data []byte
                var err error
                if native{data,err=v6.AppendNative(encodeBuffer[:0],&captured.Native,captured.At)}else{data,err=encode(encodeBuffer[:0],*captured.Observation)}
                if err!=nil{
                    resultErr=fmt.Errorf("encode observation: %w",err);writeEnabled=false;cancel();options.Metrics.addDiscarded();continue
                }
                data=append(data,'\n');encodeBuffer=data
                _,writeErr=options.Output.Write(data)
            }
            if err:=writeErr;err!=nil{
				options.Metrics.addWriteFailure()
    if errors.Is(err,storage.ErrAdmissionTimeout){options.Metrics.addDiscarded();continue}
				resultErr = fmt.Errorf("write observation: %w", err)
				writeEnabled = false
				cancel()
				options.Metrics.addDiscarded()
				continue
			}
			options.Metrics.addWritten(time.Since(writeStarted))

			count++
			if options.Count > 0 && count >= options.Count {
				writeEnabled = false
				cancel()
			}
		}
	}
}

func captureInterface(
	ctx context.Context,
	networkInterface interfaces.Interface,
	topology map[string]interfaces.Interface,
	sensorID string,
	metrics *Metrics,
	socketBufferBytes int,
    native bool,
	observations chan<- capturedObservation,
	errorsCh chan<- error,
) {
	protocol := int(hostToNetworkShort(syscall.ETH_P_ALL))
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW, protocol)
	if err != nil {
		sendError(ctx, errorsCh, fmt.Errorf("open raw socket on %s: %w", networkInterface.Name, err))
		return
	}
	defer syscall.Close(fd)

	address := &syscall.SockaddrLinklayer{
		Protocol: hostToNetworkShort(syscall.ETH_P_ALL),
		Ifindex:  networkInterface.Index,
	}
	if err := syscall.Bind(fd, address); err != nil {
		sendError(ctx, errorsCh, fmt.Errorf("bind raw socket on %s: %w", networkInterface.Name, err))
		return
	}

	timestampMode, kernelTimestampingEnabled := configureKernelTimestamping(fd)
	metrics.setTimestampMode(networkInterface.Name, timestampMode)

	receiveBuffer, receiveBufferMode := configureSocketReceiveBuffer(
		fd,
		socketBufferBytes,
	)
	metrics.setSocketReceiveBuffer(
		networkInterface.Name,
		socketBufferBytes,
		receiveBuffer,
		receiveBufferMode,
	)

	timeout := syscall.NsecToTimeval(time.Second.Nanoseconds())
	if err := syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &timeout); err != nil {
		sendError(ctx, errorsCh, fmt.Errorf("set receive timeout on %s: %w", networkInterface.Name, err))
		return
	}

	statisticsAvailable := true
	nextStatisticsPoll := time.Now().Add(statisticsPollInterval)
	defer func() {
		if !statisticsAvailable {
			return
		}

		packets, drops, err := readPacketStatistics(fd)
		if err != nil {
			metrics.markKernelStatisticsUnavailable(networkInterface.Name)
			return
		}
		metrics.addKernelStatistics(networkInterface.Name, packets, drops)
	}()

	// AF_PACKET may deliver GRO/GSO-coalesced frames larger than the interface
	// MTU. Keep enough receive space to preserve the kernel-delivered metadata
	// so those observations can be identified rather than silently truncated.
	buffer := make([]byte, 65536+256)
	control := make([]byte, syscall.CmsgSpace(16))

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		n, controlLength, receiveFlags, from, err := syscall.Recvmsg(
			fd,
			buffer,
			control,
			0,
		)
		receivedAt := time.Now().UTC()
		if err != nil {
			if errors.Is(err, syscall.EAGAIN) ||
				errors.Is(err, syscall.EWOULDBLOCK) ||
				errors.Is(err, syscall.EINTR) {
				pollPacketStatisticsIfDue(
					fd,
					networkInterface.Name,
					metrics,
					&statisticsAvailable,
					&nextStatisticsPoll,
				)
				continue
			}

			sendError(ctx, errorsCh, fmt.Errorf("receive frame on %s: %w", networkInterface.Name, err))
			return
		}
		if n <= 0 {
			continue
		}

		observedAt := receivedAt
		timestampSource := observation.TimestampSourceUserspaceFallback

		if kernelTimestampingEnabled {
			if receiveFlags&syscall.MSG_CTRUNC != 0 {
				metrics.addTimestampControlFailure(networkInterface.Name)
			} else {
				kernelObservedAt, ok, timestampErr := kernelTimestampFromControl(
					control[:controlLength],
				)
				if timestampErr != nil {
					metrics.addTimestampControlFailure(networkInterface.Name)
				} else if ok {
					observedAt = kernelObservedAt
					timestampSource = observation.TimestampSourceKernelSoftwareNS
				}
			}
		}

		metrics.addTimestampObservation(
			networkInterface.Name,
			timestampSource,
		)
		metrics.addUserspaceFrame(networkInterface.Name)

        var captured capturedObservation
        var ok bool
        if native{
            var r v6.Record
            r,ok=decode.FrameV6(buffer[:n])
            if ok{
                r.SensorID=sensorID;r.TimestampSource=timestampSource
                r.Interface=networkInterface.Name;r.InterfaceIndex=networkInterface.Index
                r.Context=captureContext(networkInterface,topology,from,r.Network)
                captured=capturedObservation{Native:r,At:observedAt}
            }
        }else{
            var observed observation.Observed
            observed,ok=decode.Frame(buffer[:n])
            if ok{
                record:=observation.New()
                record.ObservedAt=observedAt;record.SensorID=sensorID;record.TimestampSource=timestampSource
                record.Observed=observed;record.Observed.Interface=networkInterface.Name;record.Observed.InterfaceIndex=networkInterface.Index
                record.Context=captureContext(networkInterface,topology,from,&record.Observed.Network)
                captured.Observation=&record
            }
        }
        if !ok{
            metrics.addRejected(networkInterface.Name)
            pollPacketStatisticsIfDue(fd,networkInterface.Name,metrics,&statisticsAvailable,&nextStatisticsPoll)
            continue
        }
        metrics.addDecoded(networkInterface.Name)
        select{
        case observations <- captured:
        default:
            blocked:=time.Now()
            observations <- captured
            metrics.addQueueBlocked(time.Since(blocked))
        }
		metrics.addQueued(networkInterface.Name, len(observations))

		pollPacketStatisticsIfDue(
			fd,
			networkInterface.Name,
			metrics,
			&statisticsAvailable,
			&nextStatisticsPoll,
		)
	}
}

func configureSocketReceiveBuffer(fd int, requested int) (int, string) {
	mode := "default"

	if requested > 0 {
		if err := syscall.SetsockoptInt(
			fd,
			syscall.SOL_SOCKET,
			syscall.SO_RCVBUFFORCE,
			requested,
		); err == nil {
			mode = "forced"
		} else if err := syscall.SetsockoptInt(
			fd,
			syscall.SOL_SOCKET,
			syscall.SO_RCVBUF,
			requested,
		); err == nil {
			mode = "requested"
		} else {
			mode = "tuning_failed"
		}
	}

	actual, err := syscall.GetsockoptInt(
		fd,
		syscall.SOL_SOCKET,
		syscall.SO_RCVBUF,
	)
	if err != nil {
		return 0, mode + "_unreadable"
	}

	return actual, mode
}

func hostToNetworkShort(value uint16) uint16 {
	return (value<<8)&0xff00 | value>>8
}

func packetDirection(address syscall.Sockaddr) string {
	linkLayer, ok := address.(*syscall.SockaddrLinklayer)
	if !ok {
		return observation.ValueNotKnown
	}

	if linkLayer.Pkttype == syscall.PACKET_OUTGOING {
		return "egress"
	}

	return "ingress"
}

func pollPacketStatisticsIfDue(
	fd int,
	interfaceName string,
	metrics *Metrics,
	available *bool,
	nextPoll *time.Time,
) {
	if !*available || time.Now().Before(*nextPoll) {
		return
	}

	packets, drops, err := readPacketStatistics(fd)
	if err != nil {
		metrics.markKernelStatisticsUnavailable(interfaceName)
		*available = false
		return
	}

	metrics.addKernelStatistics(interfaceName, packets, drops)
	*nextPoll = time.Now().Add(statisticsPollInterval)
}

func readPacketStatistics(fd int) (uint64, uint64, error) {
	statistics := tpacketStats{}
	length := uint32(unsafe.Sizeof(statistics))

	_, _, errno := syscall.Syscall6(
		syscall.SYS_GETSOCKOPT,
		uintptr(fd),
		uintptr(solPacket),
		uintptr(packetStatistics),
		uintptr(unsafe.Pointer(&statistics)),
		uintptr(unsafe.Pointer(&length)),
		0,
	)
	if errno != 0 {
		return 0, 0, errno
	}

	if length < uint32(unsafe.Sizeof(statistics)) {
		return 0, 0, fmt.Errorf("PACKET_STATISTICS returned %d bytes, expected at least %d", length, unsafe.Sizeof(statistics))
	}

	return uint64(statistics.Packets), uint64(statistics.Drops), nil
}

func sendError(ctx context.Context, errorsCh chan<- error, err error) {
	select {
	case <-ctx.Done():
	case errorsCh <- err:
	}
}

func captureContext(networkInterface interfaces.Interface,topology map[string]interfaces.Interface,from syscall.Sockaddr,n *observation.Network)observation.Context{
 c:=observation.Context{Direction:packetDirection(from),NetworkName:observation.ValueNotKnown,SVI:observation.ValueNotKnown,Zone:observation.ValueNotKnown,VLANID:networkInterface.AssociatedVLANID}
 if n!=nil&&(n.Family=="ipv4"||n.Family=="ipv6")&&networkInterface.MTU>0&&n.Length>uint32(networkInterface.MTU){c.KernelOffloadSuspected=true}
 if networkInterface.Kind=="bridge"{c.SVI=networkInterface.Name}else if networkInterface.Master!=interfaces.ValueNoRecord{
  if master,ok:=topology[networkInterface.Master];ok&&master.Kind=="bridge"{c.SVI=master.Name}
 }
 return c
}
