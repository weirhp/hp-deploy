import React from 'react'
import { createRoot } from 'react-dom/client'
import 'xterm/css/xterm.css'
import { App } from './App'
import './style.css'

createRoot(document.getElementById('root')).render(<App />)
