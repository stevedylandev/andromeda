(() => {
  const form = document.getElementById("composer");
  if (!form) return;

  const messages = document.getElementById("messages");
  const textarea = document.getElementById("content");
  const files = document.getElementById("files");
  const sendButton = document.getElementById("send-button");
  const stopButton = document.getElementById("stop-button");
  const status = document.getElementById("composer-status");
  const modelInputs = form.querySelectorAll('[name="model"]');
  let controller = null;

  const scrollToLatest = () => {
    const last = messages.lastElementChild;
    if (last) last.scrollIntoView({ block: "nearest" });
  };

  const setBusy = (busy) => {
    sendButton.disabled = busy;
    stopButton.hidden = !busy;
    textarea.readOnly = busy;
    files.disabled = busy;
    modelInputs.forEach((input) => { input.disabled = busy; });
  };

  const setStatus = (text, isError = false) => {
    status.textContent = text;
    status.classList.toggle("error", isError);
  };

  const makeUserMessage = (text, selectedFiles) => {
    const article = document.createElement("article");
    article.className = "message user pending";
    const meta = document.createElement("div");
    meta.className = "message-meta";
    const name = document.createElement("strong");
    name.textContent = "You";
    const time = document.createElement("time");
    time.textContent = "Now";
    meta.append(name, time);
    const content = document.createElement("div");
    content.className = "message-content";
    content.textContent = text;
    article.append(meta, content);
    if (selectedFiles.length) {
      const list = document.createElement("ul");
      list.className = "attachment-list";
      for (const file of selectedFiles) {
        const chip = document.createElement("li");
        chip.className = "attachment-chip";
        chip.textContent = file.name;
        list.appendChild(chip);
      }
      article.appendChild(list);
    }
    return article;
  };

  const makeAssistantMessage = () => {
    const article = document.createElement("article");
    article.className = "message assistant streaming";
    article.innerHTML = '<div class="message-meta"><strong>Jeeves</strong><span class="streaming-label">Thinking…</span></div>' +
      '<details class="thinking" hidden><summary>Thinking...</summary><div class="thinking-text"></div></details>' +
      '<div class="message-content"></div>';
    return article;
  };

  const renderCompletedMessage = async (assistant, messageID, title) => {
    if (messageID > 0) {
      const response = await fetch(form.dataset.renderBase + messageID + "/html", {
        headers: { "Accept": "text/html" },
      });
      if (!response.ok) throw new Error("The answer was saved, but could not be rendered");
      const html = await response.text();
      const template = document.createElement("template");
      template.innerHTML = html.trim();
      if (template.content.firstElementChild) {
        assistant.replaceWith(template.content.firstElementChild);
      }
    } else {
      assistant.classList.remove("streaming");
      const label = assistant.querySelector(".streaming-label");
      if (label) label.remove();
    }

    if (title) {
      const id = document.querySelector(".chat-main").dataset.conversationId;
      const link = document.querySelector(`.conversation-link[data-conversation-id="${id}"] .conversation-title`);
      if (link) link.textContent = title;
      document.getElementById("conversation-heading").textContent = title;
      document.title = `Jeeves · ${title}`;
    }
  };

  const sseParser = (onEvent) => {
    let buffer = "";
    const consume = (block) => {
      let event = "message";
      const data = [];
      for (const line of block.split("\n")) {
        if (line.startsWith(":")) continue;
        if (line.startsWith("event:")) event = line.slice(6).trim();
        if (line.startsWith("data:")) data.push(line.slice(5).replace(/^ /, ""));
      }
      if (!data.length) return;
      try {
        onEvent(event, JSON.parse(data.join("\n")));
      } catch (error) {
        console.error("Invalid server event", error);
      }
    };
    return {
      push(chunk) {
        buffer += chunk;
        buffer = buffer.replace(/\r\n/g, "\n").replace(/\r/g, "\n");
        let boundary;
        while ((boundary = buffer.indexOf("\n\n")) !== -1) {
          consume(buffer.slice(0, boundary));
          buffer = buffer.slice(boundary + 2);
        }
      },
      finish() {
        if (buffer.trim()) consume(buffer);
        buffer = "";
      },
    };
  };

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    if (controller) return;

    const text = textarea.value.trim();
    const selectedFiles = Array.from(files.files || []);
    if (!text && !selectedFiles.length) {
      setStatus("Enter a message or attach a file.", true);
      textarea.focus();
      return;
    }

    const body = new FormData(form);
    const userMessage = makeUserMessage(text, selectedFiles);
    const assistant = makeAssistantMessage();
    const empty = document.getElementById("empty-state");
    if (empty) empty.remove();
    messages.append(userMessage, assistant);
    userMessage.classList.remove("pending");
    const thinking = assistant.querySelector(".thinking");
    const thinkingText = assistant.querySelector(".thinking-text");
    const answer = assistant.querySelector(".message-content");
    let donePromise = null;
    let responseStarted = false;
    let sawError = false;

    setBusy(true);
    setStatus("Jeeves is attending to it…");
    scrollToLatest();
    controller = new AbortController();

    const parser = sseParser((type, payload) => {
      if (type === "content") {
        answer.textContent += payload.text || "";
        const label = assistant.querySelector(".streaming-label");
        if (label) label.textContent = "Responding…";
        scrollToLatest();
      } else if (type === "reasoning") {
        thinking.hidden = false;
        thinkingText.textContent += payload.text || "";
        scrollToLatest();
      } else if (type === "error") {
        sawError = true;
        setStatus(payload.error || "The response failed.", true);
      } else if (type === "done") {
        donePromise = renderCompletedMessage(assistant, Number(payload.message_id || 0), payload.title || "");
      }
    });

    try {
      const response = await fetch(form.dataset.messageUrl, {
        method: "POST",
        body,
        headers: { "Accept": "text/event-stream" },
        signal: controller.signal,
      });
      if (!response.ok) {
        const message = await response.text();
        throw new Error(message.trim() || `Request failed (${response.status})`);
      }
      if (!(response.headers.get("content-type") || "").includes("text/event-stream")) {
        throw new Error("Your session may have expired. Reload and sign in again.");
      }
      if (!response.body) throw new Error("Streaming is not supported by this browser");
      responseStarted = true;
      textarea.value = "";
      files.value = "";
      const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        parser.push(value);
      }
      parser.finish();
      if (donePromise) await donePromise;
      if (!sawError) setStatus("");
    } catch (error) {
      if (error.name === "AbortError") {
        assistant.classList.remove("streaming");
        const label = assistant.querySelector(".streaming-label");
        if (label) label.textContent = "Stopped";
        setStatus("Stopped. Any partial response is saved; reload to render it.");
      } else {
        if (!responseStarted) {
          userMessage.remove();
          assistant.remove();
        }
        assistant.classList.remove("streaming");
        const label = assistant.querySelector(".streaming-label");
        if (label) label.remove();
        setStatus(error.message || "The request failed.", true);
      }
    } finally {
      controller = null;
      setBusy(false);
      textarea.focus();
      scrollToLatest();
    }
  });

  stopButton.addEventListener("click", () => {
    if (controller) controller.abort();
  });

  textarea.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && !event.shiftKey && !event.isComposing) {
      event.preventDefault();
      form.requestSubmit();
    }
  });

  const renameDetails = document.querySelector("details.rename");
  const renameForm = document.querySelector(".rename-form");
  if (renameDetails && renameForm) {
    renameDetails.addEventListener("toggle", () => {
      if (!renameDetails.open) return;
      const input = renameForm.querySelector("input[name='title']");
      if (input) {
        input.focus();
        input.select();
      }
    });
    renameForm.addEventListener("keydown", (event) => {
      if (event.key === "Escape") renameDetails.open = false;
    });
  }

  const copyShareLink = document.getElementById("copy-share-link");
  if (copyShareLink) {
    copyShareLink.addEventListener("click", () => {
      const url = new URL(copyShareLink.dataset.sharePath, window.location.origin).href;
      navigator.clipboard.writeText(url).then(() => {
        const label = copyShareLink.textContent;
        copyShareLink.textContent = "Copied!";
        setTimeout(() => { copyShareLink.textContent = label; }, 1500);
      });
    });
  }

  scrollToLatest();
})();
