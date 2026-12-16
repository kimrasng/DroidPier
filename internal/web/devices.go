package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"time"

	"droidpier/internal/host"
	"droidpier/internal/profile"
)

type accountView struct {
	Username, DisplayName   string
	Admin, Disabled, HasKey bool
}

func viewAccount(a account) accountView {
	return accountView{a.Username, a.DisplayName, a.Admin, a.Disabled, a.ADBKey != ""}
}

type deviceView struct {
	Name, Kind, IP, Owner string
	API, Port             int
	Status, Detail        string
	Commands              []string
	CanAssign, CanControl bool
}

type pageView struct {
	Viewer                         accountView
	CSRF, Notice, Error, HostError string
	Users                          []accountView
	Devices                        []deviceView
	JobBusy                        bool
	Install                        *installView
	InstallHelp                    string
	Laptops                        []laptopView
	Forwarding                     bool
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	user, ok, err := s.authenticate(r)
	if err != nil {
		s.databaseError(w, err)
		return
	}
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	s.mu.Lock()
	if sess, ok := s.sessions[user.token]; ok {
		sess.notice, sess.install = "", nil
		s.sessions[user.token] = sess
	}
	s.mu.Unlock()
	s.dashboard(w, r, user, http.StatusOK, user.notice, "")
}

func (s *server) dashboard(w http.ResponseWriter, r *http.Request, user principal, status int, notice, issue string) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	avds, hostErr := s.host.List(ctx)
	c, err := s.store.view()
	if err != nil {
		s.databaseError(w, err)
		return
	}
	a := c.Users[user.Username]
	if a.Disabled || a.Revision != user.Revision {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	page := pageView{Viewer: viewAccount(a), CSRF: user.csrf, Notice: notice, Error: issue,
		Install: user.install, InstallHelp: s.installHelp(), Laptops: laptopViews(c, a), Forwarding: s.sshdConfigured()}
	if a.Admin {
		for _, member := range c.Users {
			page.Users = append(page.Users, viewAccount(member))
		}
		sort.Slice(page.Users, func(i, j int) bool { return page.Users[i].Username < page.Users[j].Username })
		if hostErr != nil {
			page.HostError = hostMessage(hostErr)
		}
	}
	for name, p := range c.Phones {
		if a.Admin || p.Owner == a.Username {
			row := deviceView{Name: name, Kind: "phone", IP: p.IP, Port: p.Port, Owner: p.Owner,
				Status: "등록됨", Detail: "무선 디버깅에서 연결 포트와 페어링 포트를 따로 확인하세요.", CanAssign: a.Admin}
			row.Commands = s.commands(row)
			page.Devices = append(page.Devices, row)
		}
	}
	seen := make(map[string]bool)
	for _, avd := range avds {
		owner := c.AVDOwners[avd.Name]
		if task, ok := c.Jobs[avd.Name]; ok && task.Running {
			// During creation the backend can see an incomplete registration.
			continue
		}
		seen[avd.Name] = true
		if !a.Admin && owner != a.Username {
			continue
		}
		registered := avd.ADBPort != 0
		row := deviceView{Name: avd.Name, Kind: "avd", API: avd.API, Port: avd.ADBPort, Owner: owner,
			Status: avdStatus(avd.Status), CanAssign: a.Admin && registered, CanControl: a.Admin && registered}
		if a.Admin {
			row.Detail = c.Jobs[avd.Name].Error
		}
		if registered {
			row.Commands = s.commands(row)
		}
		page.Devices = append(page.Devices, row)
	}
	for name, task := range c.Jobs {
		if task.Running && a.Admin {
			page.JobBusy = true
		}
		if seen[name] || (!a.Admin && (!task.Running || task.Owner != a.Username)) {
			continue
		}
		row := deviceView{Name: name, Kind: "avd", API: task.API, Owner: task.Owner, Status: "생성 중"}
		if !task.Running {
			row.Status, row.Detail = "생성 실패", task.Error
		}
		page.Devices = append(page.Devices, row)
	}
	if hostErr != nil {
		for name, owner := range c.AVDOwners {
			if seen[name] || (!a.Admin && owner != a.Username) {
				continue
			}
			page.Devices = append(page.Devices, deviceView{Name: name, Kind: "avd", Owner: owner, Status: "호스트 확인 불가"})
		}
	}
	sort.Slice(page.Devices, func(i, j int) bool {
		left, right := page.Devices[i], page.Devices[j]
		if left.Kind == right.Kind {
			return left.Name < right.Name
		}
		return left.Kind < right.Kind
	})
	s.render(w, status, "dashboard", page)
}

func (s *server) commands(row deviceView) []string {
	if row.Owner == "" {
		return nil
	}
	name := profile.DeviceName(profile.Kind(row.Kind), row.Name)
	base := fmt.Sprintf("remote-android profile add %s --ssh %s", name, s.SSHTarget)
	connect := "remote-android connect " + name
	if row.Kind == "phone" {
		return []string{fmt.Sprintf("%s --phone %s --port %d", base, row.IP, row.Port), connect + " --pair-port <페어링-포트>", connect}
	}
	return []string{fmt.Sprintf("%s --avd-port %d", base, row.Port), connect}
}

func avdStatus(state string) string {
	switch state {
	case "active":
		return "서비스 실행 중"
	case "inactive":
		return "중지됨"
	case "failed":
		return "서비스 실패"
	case "activating":
		return "서비스 시작 중"
	case "deactivating":
		return "서비스 중지 중"
	case "incomplete":
		return "등록 미완료"
	default:
		return "서비스 상태 확인 불가"
	}
}

func hostMessage(err error) string {
	if errors.Is(err, host.ErrUnavailable) {
		return "AVD 기능은 Ubuntu 호스트에서 실행해야 합니다. 이 서버에서는 사용자와 실제 기기 정보를 관리할 수 있습니다."
	}
	return err.Error()
}

func (s *server) savePhone(w http.ResponseWriter, r *http.Request, user principal) {
	name, ip, mode := r.PostForm.Get("name"), r.PostForm.Get("ip"), r.PostForm.Get("mode")
	port, err := strconv.Atoi(r.PostForm.Get("port"))
	record := profile.Profile{Name: name, SSH: s.SSHTarget, Kind: profile.Phone, Phone: ip, Port: port}
	if err != nil || record.Validate() != nil || (mode != "create" && mode != "update") {
		s.finish(w, r, user, formError("기기 이름, 무선 디버깅 IP와 연결 포트(1~65535)를 확인하세요."), "")
		return
	}
	if serverAddress(netip.MustParseAddr(ip)) {
		s.finish(w, r, user, formError("서버 자신의 주소는 실제 기기로 등록할 수 없습니다. 휴대폰의 무선 디버깅 IP를 입력하세요."), "")
		return
	}
	ip = netip.MustParseAddr(ip).Unmap().String()
	err = s.store.edit(func(c *catalog) error {
		existing, exists := c.Phones[name]
		if (mode == "create") == exists {
			return formError("기기가 이미 등록되어 있거나 수정할 기기를 찾을 수 없습니다.")
		}
		for other, p := range c.Phones {
			if p.IP == ip && p.Port == port && other != name {
				return formError("이 IP와 포트를 사용하는 기기가 이미 등록되어 있습니다.")
			}
		}
		c.Phones[name] = phone{IP: ip, Port: port, Owner: existing.Owner}
		return nil
	})
	s.finish(w, r, user, err, "실제 기기 정보를 저장했습니다.")
}

func (s *server) assignDevice(w http.ResponseWriter, r *http.Request, user principal) {
	kind, name, owner := r.PostForm.Get("kind"), r.PostForm.Get("name"), r.PostForm.Get("owner")
	if !r.PostForm.Has("owner") {
		s.finish(w, r, user, formError("할당할 사용자 또는 미할당을 선택하세요."), "")
		return
	}
	switch kind {
	case "phone":
		// Phone existence is verified below in the same transaction.
	case "avd":
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		avds, err := s.host.List(ctx)
		if err != nil {
			s.finish(w, r, user, formError(hostMessage(err)), "")
			return
		}
		found := false
		for _, avd := range avds {
			if avd.Name == name && avd.ADBPort != 0 {
				found = true
				break
			}
		}
		if !found {
			s.finish(w, r, user, formError("등록을 마친 AVD를 찾을 수 없습니다."), "")
			return
		}
	default:
		s.finish(w, r, user, formError("기기 종류를 확인하세요."), "")
		return
	}
	err := s.store.edit(func(c *catalog) error {
		previous := c.AVDOwners[name]
		p, exists := c.Phones[name]
		if kind == "phone" {
			if !exists {
				return formError("등록된 실제 기기를 찾을 수 없습니다.")
			}
			previous = p.Owner
		} else if c.Jobs[name].Running {
			return formError("AVD가 생성 중입니다.")
		}
		if owner != "" && owner != previous {
			if a, ok := c.Users[owner]; !ok || a.Disabled {
				return formError("활성 사용자를 선택하세요.")
			}
		}
		if kind == "phone" {
			p.Owner = owner
			c.Phones[name] = p
		} else if owner == "" {
			delete(c.AVDOwners, name)
		} else {
			c.AVDOwners[name] = owner
		}
		return nil
	})
	s.finish(w, r, user, err, "웹 기기 할당을 변경했습니다.")
}

func (s *server) createAVD(w http.ResponseWriter, r *http.Request, user principal) {
	name, owner := r.PostForm.Get("name"), r.PostForm.Get("owner")
	api, err := strconv.Atoi(r.PostForm.Get("api"))
	if err != nil || api < 21 || api > 100 || profile.ValidateName(name) != nil {
		s.finish(w, r, user, formError("AVD 이름과 Android API 레벨을 확인하세요 (21~100)."), "")
		return
	}
	if !s.hostOps.TryLock() {
		s.finish(w, r, user, formError("다른 AVD 작업이 진행 중입니다."), "")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	avds, err := s.host.List(ctx)
	cancel()
	if err != nil {
		s.hostOps.Unlock()
		s.finish(w, r, user, formError(hostMessage(err)), "")
		return
	}
	for _, avd := range avds {
		if avd.Name == name {
			s.hostOps.Unlock()
			s.finish(w, r, user, formError("같은 이름의 AVD가 이미 있습니다. 기존 등록을 확인하세요."), "")
			return
		}
	}
	var key string
	task := job{Owner: owner, API: api, Running: true}
	err = s.store.edit(func(c *catalog) error {
		if s.ctx.Err() != nil {
			return formError("웹 서버가 종료 중입니다.")
		}
		a, ok := c.Users[owner]
		if !ok || a.Disabled || a.ADBKey == "" {
			return formError("ADB 공개 키가 등록된 활성 사용자를 선택하세요.")
		}
		if c.Jobs[name].Running {
			return formError("이 AVD는 이미 생성 중입니다.")
		}
		delete(c.AVDOwners, name) // A stale assignment may remain after out-of-band host maintenance.
		c.Jobs[name], key = task, a.ADBKey
		return nil
	})
	if err != nil {
		s.hostOps.Unlock()
		s.finish(w, r, user, err, "")
		return
	}
	s.jobs.Go(func() {
		defer s.hostOps.Unlock()
		ctx, cancel := context.WithTimeout(s.ctx, 45*time.Minute)
		defer cancel()
		_, createErr := s.host.Create(ctx, name, task.API, []byte(key))
		err := s.store.edit(func(c *catalog) error {
			if createErr != nil {
				task.Running, task.Error = false, hostMessage(createErr)
				c.Jobs[name] = task
				return nil
			}
			delete(c.Jobs, name)
			if a, ok := c.Users[owner]; ok && !a.Disabled {
				c.AVDOwners[name] = owner
			}
			return nil
		})
		if err != nil {
			s.logger.Printf("AVD %s 생성 결과를 저장하지 못했습니다: %v", name, err)
		}
		s.syncKeys()
	})
	s.finish(w, r, user, nil, "AVD 생성을 시작했습니다. 작업 상태는 기기 목록에서 확인하세요.")
}

func (s *server) setAVDState(w http.ResponseWriter, r *http.Request, user principal) {
	action := r.PostForm.Get("action")
	if action != "start" && action != "stop" {
		s.finish(w, r, user, formError("AVD 작업을 확인하세요."), "")
		return
	}
	if !s.hostOps.TryLock() {
		s.finish(w, r, user, formError("다른 AVD 작업이 진행 중입니다."), "")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	err := s.host.SetRunning(ctx, r.PostForm.Get("name"), action == "start")
	cancel()
	s.hostOps.Unlock()
	if err != nil {
		err = formError(hostMessage(err))
	}
	s.finish(w, r, user, err, "AVD 서비스 상태를 변경했습니다.")
}
