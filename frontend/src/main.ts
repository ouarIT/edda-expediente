import { mount } from 'svelte';
import App from './App.svelte';

const target = document.getElementById('app');
if (!target) {
  throw new Error('Contenedor principal #app no encontrado');
}

mount(App, { target });
