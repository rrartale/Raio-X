package core

import (
	"errors"
	"runtime"
	"strings"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// Leitura rápida (sem PowerShell): tarefas agendadas e atalhos pelo COM do
// Windows, serviços pelo Gerenciador de Serviços. Tudo somente leitura.

// readServices lista os serviços de início automático.
func readServices() ([]psService, error) {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return nil, err
	}
	m := &mgr.Mgr{Handle: h}
	defer m.Disconnect()
	names, err := m.ListServices()
	if err != nil {
		return nil, err
	}
	var out []psService
	for _, n := range names {
		p, _ := windows.UTF16PtrFromString(n)
		sh, err := windows.OpenService(h, p, windows.SERVICE_QUERY_CONFIG|windows.SERVICE_QUERY_STATUS)
		if err != nil {
			continue
		}
		s := &mgr.Service{Name: n, Handle: sh}
		cfg, err := s.Config()
		if err != nil || cfg.StartType != mgr.StartAutomatic {
			s.Close()
			continue
		}
		it := psService{Name: n, Display: cfg.DisplayName, Path: cfg.BinaryPathName, Delayed: cfg.DelayedAutoStart, Desc: cfg.Description}
		if st, err := s.Query(); err == nil && st.State == svc.Running {
			it.State = "Running"
		}
		s.Close()
		out = append(out, it)
	}
	return out, nil
}

// comStartup lê os alvos dos atalhos e as tarefas que disparam ao entrar ou
// ao ligar (fora de \Microsoft\).
func comStartup(linkFiles []string) (ps psStartup, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if e := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); e != nil {
		var oe *ole.OleError
		if !errors.As(e, &oe) || (oe.Code() != 1 && oe.Code() != 0) { // S_FALSE: já iniciado
			return ps, e
		}
	}
	defer ole.CoUninitialize()
	defer func() {
		if r := recover(); r != nil {
			err = errors.New("falha ao ler pelo COM")
		}
	}()

	if len(linkFiles) > 0 {
		if sh, e := dispatch("WScript.Shell"); e == nil {
			for _, f := range linkFiles {
				v, e := oleutil.CallMethod(sh, "CreateShortcut", f)
				if e != nil {
					continue
				}
				l := v.ToIDispatch()
				ps.Links = append(ps.Links, psLink{File: f, Target: propString(l, "TargetPath"), Args: propString(l, "Arguments")})
				l.Release()
			}
			sh.Release()
		}
	}

	sched, e := dispatch("Schedule.Service")
	if e != nil {
		return ps, e
	}
	defer sched.Release()
	if _, e := oleutil.CallMethod(sched, "Connect"); e != nil {
		return ps, e
	}
	rv, e := oleutil.CallMethod(sched, "GetFolder", `\`)
	if e != nil {
		return ps, e
	}
	root := rv.ToIDispatch()
	defer root.Release()
	walkTaskFolder(root, &ps.Tasks, 0)
	return ps, nil
}

func dispatch(progID string) (*ole.IDispatch, error) {
	unk, err := oleutil.CreateObject(progID)
	if err != nil {
		return nil, err
	}
	defer unk.Release()
	return unk.QueryInterface(ole.IID_IDispatch)
}

func prop(d *ole.IDispatch, name string) *ole.VARIANT {
	v, err := oleutil.GetProperty(d, name)
	if err != nil {
		return nil
	}
	return v
}

func propString(d *ole.IDispatch, name string) string {
	if v := prop(d, name); v != nil {
		defer v.Clear()
		if s, ok := v.Value().(string); ok {
			return s
		}
	}
	return ""
}

func propInt(d *ole.IDispatch, name string) int64 {
	if v := prop(d, name); v != nil {
		defer v.Clear()
		switch x := v.Value().(type) {
		case int32:
			return int64(x)
		case int64:
			return x
		case int16:
			return int64(x)
		case uint8:
			return int64(x)
		case int8:
			return int64(x)
		}
	}
	return 0
}

func propObj(d *ole.IDispatch, name string) *ole.IDispatch {
	if v := prop(d, name); v != nil && v.VT == ole.VT_DISPATCH {
		return v.ToIDispatch()
	}
	return nil
}

func eachItem(coll *ole.IDispatch, f func(*ole.IDispatch)) {
	if coll == nil {
		return
	}
	_ = oleutil.ForEach(coll, func(v *ole.VARIANT) error {
		if v.VT == ole.VT_DISPATCH {
			d := v.ToIDispatch()
			f(d)
		}
		return nil
	})
}

const (
	taskTriggerBoot  = 8
	taskTriggerLogon = 9
	taskStateOff     = 1
	taskStateRunning = 4
	taskRunHighest   = 1
	taskEnumHidden   = 1
)

func walkTaskFolder(folder *ole.IDispatch, out *[]psTask, depth int) {
	if depth > 12 {
		return
	}
	path := propString(folder, "Path")
	if strings.HasPrefix(strings.ToLower(path), `\microsoft`) {
		return
	}
	taskPath := path
	if !strings.HasSuffix(taskPath, `\`) {
		taskPath += `\`
	}
	if v, err := oleutil.CallMethod(folder, "GetTasks", taskEnumHidden); err == nil {
		tasks := v.ToIDispatch()
		eachItem(tasks, func(t *ole.IDispatch) {
			defer t.Release()
			def := propObj(t, "Definition")
			if def == nil {
				return
			}
			defer def.Release()
			var trig []string
			if tr := propObj(def, "Triggers"); tr != nil {
				eachItem(tr, func(x *ole.IDispatch) {
					switch propInt(x, "Type") {
					case taskTriggerLogon:
						trig = append(trig, "logon")
					case taskTriggerBoot:
						trig = append(trig, "boot")
					}
					x.Release()
				})
				tr.Release()
			}
			if len(trig) == 0 {
				return
			}
			pt := psTask{Path: taskPath, Name: propString(t, "Name"), Triggers: trig, State: "Ready"}
			switch propInt(t, "State") {
			case taskStateOff:
				pt.State = "Disabled"
			case taskStateRunning:
				pt.State = "Running"
			}
			if ac := propObj(def, "Actions"); ac != nil {
				eachItem(ac, func(x *ole.IDispatch) {
					if propInt(x, "Type") == 0 { // executar programa
						pt.Actions = append(pt.Actions, struct {
							Exe  string `json:"exe"`
							Args string `json:"args"`
						}{propString(x, "Path"), propString(x, "Arguments")})
					}
					x.Release()
				})
				ac.Release()
			}
			if pr := propObj(def, "Principal"); pr != nil {
				pt.User = propString(pr, "UserId")
				if propInt(pr, "RunLevel") == taskRunHighest {
					pt.Level = "Highest"
				}
				pr.Release()
			}
			if ri := propObj(def, "RegistrationInfo"); ri != nil {
				pt.Author = propString(ri, "Author")
				pt.Desc = propString(ri, "Description")
				ri.Release()
			}
			*out = append(*out, pt)
		})
		tasks.Release()
	}
	if v, err := oleutil.CallMethod(folder, "GetFolders", 0); err == nil {
		subs := v.ToIDispatch()
		eachItem(subs, func(f *ole.IDispatch) {
			walkTaskFolder(f, out, depth+1)
			f.Release()
		})
		subs.Release()
	}
}
