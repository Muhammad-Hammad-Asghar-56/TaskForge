@echo off
title TaskForge - Live activity
python "%~dp0logs.py"
if errorlevel 1 pause
