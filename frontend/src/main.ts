import { mount } from 'svelte';
import './app.css';
import App from './App.svelte';
import { setBackend } from './lib/ipc-client';

async function bootstrap() {
  try {
    const probe = await fetch('/wails/runtime.js', { method: 'HEAD' });
    const contentType = (probe.headers.get('content-type') || '').toLowerCase();
    if (probe.ok && contentType.includes('javascript')) {
      const { createWailsBackend } = await import('./lib/wails-adapter');
      setBackend(createWailsBackend());
    }
  } catch {
    // Standalone browser preview mode keeps the default in-memory preview backend.
  }

  const target = document.getElementById('app');
  if (!target) {
    throw new Error('Contenedor principal #app no encontrado');
  }

  mount(App, { target });
}

void bootstrap();
