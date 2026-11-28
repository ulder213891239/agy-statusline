@echo off
rem agy 代理包装：agy.exe（Go）不读 Windows 系统代理，裸跑直连 Google 会超时。
rem 只在本进程内注入代理变量；已显式设置过的不覆盖。
if not defined HTTP_PROXY set "HTTP_PROXY=http://127.0.0.1:7890"
if not defined HTTPS_PROXY set "HTTPS_PROXY=http://127.0.0.1:7890"
if not defined NO_PROXY set "NO_PROXY=localhost,127.0.0.1,::1"
"%~dp0agy.exe" %*
