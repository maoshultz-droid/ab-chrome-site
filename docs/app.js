const root=document.documentElement;
const language=document.querySelector('#lang');
const theme=document.querySelector('#theme');
const primary=document.querySelector('#primary');
const platform=navigator.platform;
const choice=/Mac/.test(platform)&&navigator.maxTouchPoints<2 ? ['mac','macOS · Apple Silicon'] :
  /Win/.test(platform) ? ['win','Windows x64'] :
  /Linux x86_64/.test(platform) ? ['linux','Ubuntu amd64'] : null;
if(choice){
  primary.href=document.getElementById(choice[0]).href;
  primary.textContent='Скачать · '+choice[1];
  primary.dataset.en='Download · '+choice[1];
}
const labels=[...document.querySelectorAll('[data-en]')];
labels.forEach(el=>el.dataset.ru=el.textContent);
function setLanguage(en){
  root.lang=en?'en':'ru';
  updateScreenshot();
  labels.forEach(el=>el.textContent=el.dataset[root.lang]);
  document.title=en?'AB Chrome — Ad filtering for Chrome':'AB Chrome — блокировка рекламы в Chrome';
  language.textContent=en?'RU':'EN';
  language.lang=en?'ru':'en';
  theme.setAttribute('aria-label',en?theme.dataset.label:'Сменить тему');
}
function updateScreenshot(){
  const style=root.classList.contains('dark')?'dark':'light';
  const image=document.querySelector('#settings');
  image.src='mac-'+root.lang+'-'+style+'.png';
  image.alt=root.lang==='ru'?'Основные настройки AB Chrome в macOS':'AB Chrome general settings on macOS';
}
function setTheme(dark){
  root.classList.toggle('dark',dark);
  updateScreenshot();
  theme.textContent=dark?'☀':'☾';
}
language.onclick=()=>setLanguage(root.lang==='ru');
theme.onclick=()=>setTheme(!root.classList.contains('dark'));
setLanguage(!navigator.language.startsWith('ru'));
setTheme(matchMedia('(prefers-color-scheme: dark)').matches);
