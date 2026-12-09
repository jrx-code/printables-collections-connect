import { defineModule } from '@prusa/connect-ui/slots';
import { holdHost } from './host';
import Page from './page.svelte';

export default defineModule((host) => {
  holdHost(host);
  host.register.page('collections', Page);
});
