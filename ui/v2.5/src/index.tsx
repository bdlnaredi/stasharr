import { ApolloProvider } from "@apollo/client";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import { App } from "./App";
import { getClient } from "./core/StashService";
import { baseURL, getPlatformURL } from "./core/createClient";
import "./index.scss";
import { registerStasharrApp } from "./components/Stasharr/pwa";

const root = createRoot(document.getElementById("root")!);

// commit the initial render synchronously, matching ReactDOM.render, before
// the custom javascript is loaded. Lazy-loaded routes and content that waits on
// queries still mount later, so custom javascript cannot rely on them existing.
flushSync(() => {
  root.render(
    <>
      <link
        rel="stylesheet"
        type="text/css"
        href={getPlatformURL("css").toString()}
      />
      <BrowserRouter basename={baseURL}>
        <ApolloProvider client={getClient()}>
          <App />
        </ApolloProvider>
      </BrowserRouter>
    </>
  );
});

const script = document.createElement("script");
script.src = getPlatformURL("javascript").toString();
document.body.appendChild(script);

// Stasharr: installable app (service worker and install prompt)
registerStasharrApp();
