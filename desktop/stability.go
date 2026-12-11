package main

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const rounds = 13
const cadence = 15 * time.Second

type samples struct {
	count, valid, changes, official, ipFails, apiFails, timeouts, joint, unexpected int
	last                                                                            netip.Addr
	lines                                                                           []string
}
type reading struct {
	value   string
	timeout bool
}

func (s *samples) add(now time.Time, ip, api reading) {
	s.count++
	addr, e := netip.ParseAddr(ip.value)
	exit := "出口读取失败"
	hasIP := e == nil && addr.IsGlobalUnicast() && !addr.IsPrivate()
	if hasIP {
		addr = addr.Unmap()
		s.valid++
		exit = "出口已读取"
		if s.last.IsValid() {
			exit = "出口未变"
			if addr != s.last {
				s.changes++
				exit = "出口变化"
			}
		}
		s.last = addr
	} else {
		s.ipFails++
		if ip.timeout {
			exit = "出口查询超时"
		}
	}
	status, e := strconv.Atoi(api.value)
	ok := e == nil && status >= 100 && status < 600
	endpoint := "连接失败"
	if ok {
		s.official++
		endpoint = fmt.Sprintf("HTTP %d", status)
		if status == 401 {
			endpoint += "（匿名预期）"
		} else if status == 429 {
			endpoint += "（核对额度或限流）"
		}
		if status != 401 {
			s.unexpected++
		}
	} else {
		s.apiFails++
		if api.timeout {
			endpoint = "超时"
		}
		if !hasIP {
			s.joint++
		}
	}
	if ip.timeout {
		s.timeouts++
	}
	if api.timeout {
		s.timeouts++
	}
	s.lines = append(s.lines, fmt.Sprintf("%s    %s    OpenAI %s", now.Format("15:04:05"), exit, endpoint))
}
func (s samples) summary(config []finding) string {
	var local []string
	for _, r := range config {
		if r.State == "需处理" {
			local = append(local, r.Title)
		}
	}
	switch {
	case s.count < 3:
		return "样本不足，请跑完一次完整检测。"
	case s.joint > 0 && s.official > 0 && s.valid > 0:
		return "更像网络或代理路径间歇不稳：两个目标曾在同一轮失败，另有成功记录。请在同一台电脑换到已知稳定的网络复测。"
	case s.official == s.count && s.unexpected == 0 && len(local) > 0:
		return "OpenAI 在每轮均返回预期响应，已发现本机配置线索（" + strings.Join(local, "、") + "）。先回到对应自检，核对出错程序是否使用相同配置。"
	case s.apiFails > 0 && s.valid == s.count:
		return "出口查询一直成功，但到 OpenAI 的路径出现故障。优先核对分流规则和服务状态，再换网络复测。"
	case s.apiFails > 0:
		return "存在连接失败；单凭这台设备的数据无法区分本机网络设置和上游线路。建议另一台设备在同一网络对照检测。"
	case s.unexpected > 0:
		return "OpenAI 有 HTTP 响应，但出现非预期状态。请结合状态码核对访问限制和服务状态。"
	case s.ipFails > 0:
		return "OpenAI 每轮可达，部分出口查询失败。当前证据不足以判断代理断线。"
	case s.changes > 0:
		return "出口地址有变化，OpenAI 在采样时均可达。仅凭换 IP 无法判定断线或账号受限。"
	default:
		return "本次采样未发现线路异常。若应用仍报错，请在故障发生时复测并核对应用自己的配置。"
	}
}
func stability(ctx context.Context, d *doctor, mode string, publish func(string)) {
	config := d.inspect(ctx, mode, false)
	var s samples
	start := time.Now()
	for i := 0; i < rounds; i++ {
		if i > 0 {
			timer := time.NewTimer(time.Until(start.Add(time.Duration(i) * cadence)))
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		ipCh := make(chan reading, 1)
		go func() { ipCh <- networkReading(ctx, true) }()
		api := networkReading(ctx, false)
		ip := <-ipCh
		if ctx.Err() != nil {
			return
		}
		s.add(time.Now(), ip, api)
		head := fmt.Sprintf("采样 %d / %d　｜　出口有效 %d 次，变化 %d 次\nOpenAI 连接失败 %d 次，出口查询失败 %d 次；两个目标共超时 %d 次。", s.count, rounds, s.valid, s.changes, s.apiFails, s.ipFails, s.timeouts)
		if s.count == rounds {
			head += "\n\n" + s.summary(config) + "\n出口取自 ipify 的 IPv4 观测；应用单独配置代理或按域名分流时，OpenAI 可能使用不同出口。"
		}
		publish(head + "\n\n" + strings.Join(s.lines, "\n"))
	}
}
