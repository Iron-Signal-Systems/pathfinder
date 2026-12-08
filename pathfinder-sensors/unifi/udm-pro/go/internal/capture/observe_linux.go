//go:build linux

package capture

import (
	"context"
	"encoding/binary"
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
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
 protocolwire "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
)

const (
	packetStatistics       = 6
	packetAuxdata          = 8
	packetVLANValid        = 1 << 4
	packetVLANTPIDValid    = 1 << 6
	packetAuxdataSize      = 20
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
type nativeV7ObservationWriter interface{
 WriteNativeV7Observation(*v6.Record,*protocolwire.ControlEvidence,time.Time,[]byte)([]byte,error)
}
type nativeV7ObservationGroupWriter interface{
 WriteNativeV7Observations([]v6.Record,[]*protocolwire.ControlEvidence,[]time.Time,[]byte,int)([]byte,int,int,error)
}
const nativeGroupRecords=64 // matches the bounded managed writer contract
type capturedObservation struct {
	Observation *observation.Observation
 Native v6.Record
 Control *protocolwire.ControlEvidence
 At time.Time
}

type tpacketStats struct {
	Packets uint32
	Drops   uint32
}

// Observe captures Ethernet frames from the requested interfaces, extracts
// metadata, writes one JSON observation per line, and discards packet contents.
func Observe(parent context.Context, options Options) error {
 candidate:=options.ObservationSchema==v7.Version
 native:=options.ObservationSchema==v6.Version
 // V7 uses its explicit native custody boundary or diagnostic output.
 var encode func([]byte,observation.Observation)([]byte,error)
 var err error
 if !candidate{encode,err=observationAppendEncoder(options.ObservationSchema);if err!=nil{return err}}
 if candidate{
  _,v7ok:=options.Output.(nativeV7ObservationWriter)
  if _,ok:=options.Output.(nativeObservationWriter);ok&&!v7ok{return fmt.Errorf("V7 candidate cannot write to V6-only custody")}
  if _,ok:=options.Output.(nativeObservationGroupWriter);ok&&!v7ok{return fmt.Errorf("V7 candidate cannot write to V6-only custody")}
 }
	if err:=validateInterfaceMode(options);err!=nil{return err}
 if len(options.Interfaces) == 0 && options.Dynamic==nil {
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
 exclusions, err := CompileSelfExclusions(options.SelfExclusions, options.Interfaces)
 if err != nil { return err }

 var byName map[string]interfaces.Interface
 var selected []interfaces.Interface
 if options.Dynamic==nil{
	discovered, err := interfaces.Discover()
	if err != nil {
		return fmt.Errorf("discover interfaces: %w", err)
	}

	byName = make(map[string]interfaces.Interface, len(discovered))
	for _, networkInterface := range discovered {
		byName[networkInterface.Name] = networkInterface
	}

	selected = make([]interfaces.Interface, 0, len(options.Interfaces))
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
 errorsCh := make(chan error, max(1,len(selected)))
 // A supervisor shutdown failure may leave a worker alive. In that case
 // never close its queue; return an explicit fatal error instead.
 fatalCapture:=make(chan error,1)
 if options.Dynamic!=nil{
  go func(){
   err:=observeDynamic(ctx,options,sensorID,native,candidate,observations)
   if err!=nil{fatalCapture<-err;return}
   close(observations)
  }()
 }else{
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
                native,candidate,options.Promiscuous,exclusions,
				observations,
				errorsCh,
                workerRuntime{registry:options.UploadRegistry},
			)
		}()
	}

	go func() {
		captureWG.Wait()
		close(observations)
	}()
 }

	count := 0
	parentDone := parent.Done()
	writeEnabled := true
	var resultErr error
	var encodeBuffer []byte
 nativeOutput,_:=options.Output.(nativeObservationWriter)
 groupedOutput,_:=options.Output.(nativeObservationGroupWriter)
 candidateOutput,_:=options.Output.(nativeV7ObservationWriter)
 candidateGrouped,_:=options.Output.(nativeV7ObservationGroupWriter)
 var groupedControls [nativeGroupRecords]*protocolwire.ControlEvidence
 var groupedRecords [nativeGroupRecords]v6.Record
 var groupedTimes [nativeGroupRecords]time.Time

	for {
		select {
		case <-parentDone:
			parentDone = nil
			cancel()

        case err:=<-fatalCapture:
            cancel()
            // The queue may still have producers; do not close it.
            // Report the failure instead of asserting complete shutdown.
            return errors.Join(resultErr,err)
		case err := <-errorsCh:
			if err != nil && resultErr == nil {
				resultErr = err
			}
			cancel()

		case captured, ok := <-observations:
			if !ok {
                // Workers may have enqueued their last error before the
                // queue closed. Do not let channel selection hide it.
                select{case err:=<-errorsCh:if resultErr==nil{resultErr=err};default:}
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
            if (native&&groupedOutput!=nil||candidate&&candidateGrouped!=nil)&&options.ObservationWriteBytes>0&&options.Count==0{
                groupedRecords[0]=captured.Native;groupedTimes[0]=captured.At;groupedControls[0]=captured.Control
                size:=1
                drain:
                for size<nativeGroupRecords{
                    select{
                    case next,open:=<-observations:
                        if !open{break drain}
                        groupedRecords[size]=next.Native;groupedTimes[size]=next.At;groupedControls[size]=next.Control;size++
                    default:break drain
                    }
                }
                started:=time.Now()
                var written,expired int
                var groupErr error
                if candidate{
                 encodeBuffer,written,expired,groupErr=candidateGrouped.WriteNativeV7Observations(groupedRecords[:size],groupedControls[:size],groupedTimes[:size],encodeBuffer,options.ObservationWriteBytes)
                }else{
                 encodeBuffer,written,expired,groupErr=groupedOutput.WriteNativeObservations(groupedRecords[:size],groupedTimes[:size],encodeBuffer,options.ObservationWriteBytes)
                }
                clear(groupedRecords[:size]);clear(groupedControls[:size])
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
            if candidate&&candidateOutput!=nil{
                encodeBuffer,writeErr=candidateOutput.WriteNativeV7Observation(&captured.Native,captured.Control,captured.At,encodeBuffer)
            }else if native&&nativeOutput!=nil{
                encodeBuffer,writeErr=nativeOutput.WriteNativeObservation(&captured.Native,captured.At,encodeBuffer)
            }else{
                var data []byte
                var err error
                if candidate{data,err=v7.AppendNativeControl(encodeBuffer[:0],&captured.Native,captured.Control,captured.At)}else if native{data,err=v6.AppendNative(encodeBuffer[:0],&captured.Native,captured.At)}else{data,err=encode(encodeBuffer[:0],*captured.Observation)}
                if err!=nil{
                    resultErr=fmt.Errorf("encode observation: %w",err);writeEnabled=false;cancel();options.Metrics.addDiscarded();continue
                }
                data=append(data,'\n');encodeBuffer=data
                var written int
                written,writeErr=options.Output.Write(data)
                if writeErr==nil&&written!=len(data){writeErr=fmt.Errorf("short observation write: %d/%d",written,len(data))}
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

type workerRuntime struct{
 hotplug bool
 registry *UploadRegistry
}

func captureInterface(
	ctx context.Context,
	networkInterface interfaces.Interface,
	topology map[string]interfaces.Interface,
	sensorID string,
	metrics *Metrics,
	socketBufferBytes int,
    native,candidate,promiscuous bool,
    exclusions []SelfExclusion,
	observations chan<- capturedObservation,
	errorsCh chan<- error,
  runtimeOptions ...workerRuntime,
) {
	var runtime workerRuntime
 if len(runtimeOptions)>0{runtime=runtimeOptions[0]}
 hotplug:=runtime.hotplug
 // No packet delivery before the interface-specific bind.
 protocol := 0
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, protocol)
	if err != nil {
		sendError(ctx, errorsCh, fmt.Errorf("open raw socket on %s: %w", networkInterface.Name, err))
		return
	}
	defer syscall.Close(fd)

	// Recover hardware-stripped VLAN headers before decoding. Do not claim
	// complete capture when the socket cannot expose the required metadata.
	if err := syscall.SetsockoptInt(fd, solPacket, packetAuxdata, 1); err != nil {
		sendError(ctx, errorsCh, fmt.Errorf("enable PACKET_AUXDATA on %s: %w", networkInterface.Name, err))
		return
	}

	address := &syscall.SockaddrLinklayer{
		Protocol: hostToNetworkShort(syscall.ETH_P_ALL),
		Ifindex:  networkInterface.Index,
	}
	if err := syscall.Bind(fd, address); err != nil {
		sendError(ctx, errorsCh, fmt.Errorf("bind raw socket on %s: %w", networkInterface.Name, err))
		return
	}

 if promiscuous{
  if err:=enablePacketPromiscuous(fd,networkInterface.Index);err!=nil{
   sendError(ctx,errorsCh,fmt.Errorf("enable socket promiscuous membership on %s: %w",networkInterface.Name,err));return
  }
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
	control := make([]byte, syscall.CmsgSpace(16)+syscall.CmsgSpace(packetAuxdataSize))

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		n, controlLength, receiveFlags, from, err := syscall.Recvmsg(
			fd,
			buffer[:len(buffer)-4], // reserve space for one stripped VLAN header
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

		if receiveFlags&syscall.MSG_CTRUNC != 0 {
			metrics.addTimestampControlFailure(networkInterface.Name)
			sendError(ctx, errorsCh, fmt.Errorf("truncated ancillary capture metadata on %s", networkInterface.Name))
			return
		}
		messages, err := syscall.ParseSocketControlMessage(control[:controlLength])
		if err != nil {
			sendError(ctx, errorsCh, fmt.Errorf("parse ancillary metadata on %s: %w", networkInterface.Name, err))
			return
		}
		frame, err := restorePacketVLAN(buffer[:n], messages)
		if err != nil {
			sendError(ctx, errorsCh, fmt.Errorf("restore VLAN on %s: %w", networkInterface.Name, err))
			return
		}

		observedAt := receivedAt
		timestampSource := observation.TimestampSourceUserspaceFallback

		if kernelTimestampingEnabled {
			if receiveFlags&syscall.MSG_CTRUNC != 0 {
				metrics.addTimestampControlFailure(networkInterface.Name)
			} else {
				kernelObservedAt, ok, timestampErr := kernelTimestampFromMessages(
					messages,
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
        if native||candidate{
            var r v6.Record
            var control *protocolwire.ControlEvidence
            if candidate{
             var ext protocolwire.FrameProtocols
             r,ext,ok=decode.FrameWithProtocols(frame)
             // MSG_TRUNC means the kernel delivered more bytes than fit.
             // Preserve available metadata but never claim complete framing.
             if receiveFlags&syscall.MSG_TRUNC!=0&&ext.State==protocolwire.Complete{ext.State=protocolwire.Truncated}
             if ok{control=protocolwire.ControlFromFrame(ext)}
            }else{r,ok=decode.FrameV6(frame)}
            if ok{
                r.SensorID=sensorID;r.TimestampSource=timestampSource
                r.Interface=networkInterface.Name;r.InterfaceIndex=networkInterface.Index
                r.Context=captureContext(networkInterface,topology,from,r.Network)
                captured=capturedObservation{Native:r,Control:control,At:observedAt}
            }
        }else{
            var observed observation.Observed
            observed,ok=decode.Frame(frame)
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
        // Keep exclusions out of the writer queue and account for them
        // separately from decode failures and storage pressure.
        excluded := false
        if len(exclusions)>0 {
            if native||candidate {
                r := &captured.Native
                if r.TCP!=nil { excluded=excludedTCP(exclusions,networkInterface.Name,r.Ethernet,r.Network,r.TCP.Source,r.TCP.Destination) }
            } else {
                o := &captured.Observation.Observed
                excluded=excludedTCP(exclusions,networkInterface.Name,o.Ethernet,&o.Network,o.Transport.SourcePort,o.Transport.DestinationPort)
            }
        }
        if !excluded && runtime.registry!=nil && receiveFlags&syscall.MSG_TRUNC==0 {
            matcher:=runtime.registry.Snapshot()
            if native||candidate {
                r:=&captured.Native
                if r.TCP!=nil{excluded=matcher.Matches(networkInterface.Name,networkInterface.Index,r.Ethernet,r.Network,r.TCP.Source,r.TCP.Destination)}
            }else{
                o:=&captured.Observation.Observed
                excluded=matcher.Matches(networkInterface.Name,networkInterface.Index,o.Ethernet,&o.Network,o.Transport.SourcePort,o.Transport.DestinationPort)
            }
        }
        if excluded {
            metrics.addSelfExcluded()
            pollPacketStatisticsIfDue(fd,networkInterface.Name,metrics,&statisticsAvailable,&nextStatisticsPoll)
            continue
        }
        metrics.addDecoded(networkInterface.Name)
        select{
        case observations <- captured:
        default:
            blocked:=time.Now()
            if hotplug{
                select{
                case observations<-captured:
                case <-ctx.Done():
                    metrics.addQueueBlocked(time.Since(blocked))
                    metrics.addDiscarded()
                    return
                }
            }else{observations<-captured}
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


// restorePacketVLAN reconstructs only a tag explicitly reported as stripped
// by Linux tpacket_auxdata. TCI and TPID fields are native-endian in the
// control message, but Ethernet headers are network-endian. A zero TCI
// can be valid (priority tag), so only the status flag establishes presence.
// An existing inline tag is retained: it can be the inner tag of a stack.
// The current observation decoder represents the outer tag only.
func restorePacketVLAN(frame []byte, messages []syscall.SocketControlMessage) ([]byte, error) {
	for _, message := range messages {
		if message.Header.Level != solPacket || message.Header.Type != packetAuxdata {
			continue
		}
		if len(message.Data) < packetAuxdataSize {
			return nil, fmt.Errorf("short PACKET_AUXDATA: %d bytes", len(message.Data))
		}
		status := binary.NativeEndian.Uint32(message.Data[:4])
		if status&packetVLANValid == 0 {
			continue
		}
		tci := binary.NativeEndian.Uint16(message.Data[16:18])
		tpid := uint16(0x8100)
		if status&packetVLANTPIDValid != 0 {
			tpid = binary.NativeEndian.Uint16(message.Data[18:20])
		}
		if len(frame) < 14 || cap(frame)-len(frame) < 4 {
			return nil, fmt.Errorf("insufficient Ethernet frame or VLAN restoration space")
		}
		originalLength := len(frame)
		frame = frame[:originalLength+4]
		copy(frame[16:], frame[12:originalLength])
		binary.BigEndian.PutUint16(frame[12:14], tpid)
		binary.BigEndian.PutUint16(frame[14:16], tci)
		return frame, nil
	}
	return frame, nil
}

// Linux packet_mreq is a fixed 16-byte ABI. Membership belongs to this
// socket and is released automatically when it closes. No ioctl or global
// IFF_PROMISC change, no interface/VLAN configuration mutation.
func packetPromiscuousRequest(index int)([16]byte,error){
 var req [16]byte
 if index<1||uint64(index)>2147483647{return req,fmt.Errorf("invalid interface index")}
 binary.NativeEndian.PutUint32(req[:4],uint32(index))
 binary.NativeEndian.PutUint16(req[4:6],1) // PACKET_MR_PROMISC
 return req,nil
}
func enablePacketPromiscuous(fd,index int)error{
 req,err:=packetPromiscuousRequest(index);if err!=nil{return err}
 const packetAddMembership=1
 _,_,errno:=syscall.Syscall6(syscall.SYS_SETSOCKOPT,uintptr(fd),uintptr(solPacket),uintptr(packetAddMembership),uintptr(unsafe.Pointer(&req[0])),uintptr(len(req)),0)
 if errno!=0{return errno};return nil
}
