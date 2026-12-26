package api

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// The pipe closes even on an abrupt server exit. Only numeric identifiers,
// counters and fixed status names cross the process boundary.
func watchResearch(id uint) func(string, int, int) {
	if strings.HasSuffix(os.Args[0], ".test.exe") {
		return func(string, int, int) {}
	}
	script := fmt.Sprintf(`
 $labels=@{completed='完成';failed='失敗，請查看背景工作';batch_done='單批完成';budget='已達預算';sample_limit='到達取樣上限'}
 $line=[Console]::ReadLine()
 if($line -eq 'paused'){exit}
 $text='服務中斷，重啟後請查看接續進度'
 if($line){$p=$line.Split(' ');$text=$labels[$p[0]]+'　已算 '+$p[1]+' 組，計算失敗 '+$p[2]+' 筆'}
 (New-Object -ComObject WScript.Shell).Popup(('研究 #%d '+$text),30,'QuantSaaS',64) | Out-Null
 `, id)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	pipe, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		log.Printf("研究 #%d 無法啟動通知 %v", id, err)
		return func(string, int, int) {}
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			log.Printf("研究通知失敗 %v", err)
		}
	}()
	return func(status string, done, failures int) {
		defer pipe.Close()
		if status == "paused" {
			_, _ = io.WriteString(pipe, "paused\n")
			return
		}
		_, _ = fmt.Fprintf(pipe, "%s %d %d\n", status, done, failures)
	}
}
