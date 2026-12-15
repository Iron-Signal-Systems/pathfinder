package bluetooth

import (
 "context"
 "errors"
 "fmt"
 "time"
)

// Mode is the requested discovery transport, not proof of RF coverage.
type Mode string
const (
 LE Mode = "le"
 Classic Mode = "bredr"
)

// Session is owned exclusively by this discovery client. Close releases
// only its own discovery session. It must not power off the controller,
// change pairability, or stop another client's session.
type Session interface { Close(context.Context) error }

// OpenSession starts a session with the requested transport. Implementations
// must release partial acquisition on error; a failed open returns no session.
type OpenSession func(context.Context, Mode) (Session,error)

type Schedule struct {
 LEWindow time.Duration
 ClassicWindow time.Duration
 IdleWindow time.Duration
 OperationTimeout time.Duration
}

func (s Schedule) Validate() error {
 if s.LEWindow<0 || s.ClassicWindow<0 || s.LEWindow+s.ClassicWindow<=0 ||
  s.LEWindow>24*time.Hour || s.ClassicWindow>24*time.Hour ||
  s.IdleWindow<0 || s.IdleWindow>24*time.Hour ||
  s.OperationTimeout<time.Second || s.OperationTimeout>time.Minute {
  return errors.New("invalid Bluetooth discovery schedule")
 }
 return nil
}

// Run executes non-overlapping discovery windows. A zero duration disables
// that transport. Failures end the schedule for the calling supervisor to
// report and apply bounded retry. Cancellation still releases the session
// with a fresh, bounded cleanup context.
func (s Schedule) Run(ctx context.Context, open OpenSession) error {
 return s.run(ctx,open,waitWindow)
}

func waitWindow(ctx context.Context,d time.Duration) error {
 if d==0{return ctx.Err()}
 t:=time.NewTimer(d)
 defer t.Stop()
 select{case <-t.C:return nil;case <-ctx.Done():return ctx.Err()}
}

func (s Schedule) run(ctx context.Context,open OpenSession,wait func(context.Context,time.Duration)error) error {
 if err:=s.Validate();err!=nil{return err}
 if open==nil{return errors.New("missing Bluetooth discovery session provider")}
 for ctx.Err()==nil {
  for _,w:=range []struct{mode Mode;duration time.Duration}{{LE,s.LEWindow},{Classic,s.ClassicWindow}} {
   if w.duration==0{continue}
   if ctx.Err()!=nil{return nil}
   start,cancel:=context.WithTimeout(ctx,s.OperationTimeout)
   session,err:=open(start,w.mode)
   cancel()
   if err!=nil {
    if ctx.Err()!=nil&&errors.Is(err,ctx.Err()){return nil}
    return fmt.Errorf("open %s discovery: %w",w.mode,err)
   }
   if session==nil{return errors.New("discovery provider returned nil session")}
   waitErr:=wait(ctx,w.duration)
   cleanup,done:=context.WithTimeout(context.Background(),s.OperationTimeout)
   closeErr:=session.Close(cleanup)
   done()
   if closeErr!=nil{return fmt.Errorf("close %s discovery: %w",w.mode,closeErr)}
   if waitErr!=nil {
    if ctx.Err()!=nil&&errors.Is(waitErr,ctx.Err()){return nil}
    return waitErr
   }
  }
  if err:=wait(ctx,s.IdleWindow);err!=nil{
   if ctx.Err()!=nil&&errors.Is(err,ctx.Err()){return nil}
   return err
  }
 }
 return nil
}
