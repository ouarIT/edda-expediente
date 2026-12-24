import { mount } from 'svelte';
import './app.css';
import App from './App.svelte';

const target = document.getElementById('app');
if (!target) {
  throw new Error('Contenedor principal #app no encontrado');
}

mount(App, { target });
