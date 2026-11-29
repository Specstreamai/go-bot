import { createRoot } from 'react-dom/client'
import { App } from './App'
import { LocaleProvider } from './locale'
import { ThemeProvider } from './layout/Theme'
import { CompanionProvider } from './companions/CompanionContext'
import '@fontsource-variable/inter/wght.css'
import './styles/app.css'

createRoot(document.getElementById('root')!).render(<LocaleProvider><ThemeProvider><CompanionProvider><App /></CompanionProvider></ThemeProvider></LocaleProvider>)
