// Copy buttons for caption blocks: copies the .cap text minus its label.
document.querySelectorAll(".cap").forEach(function (cap) {
  var btn = document.createElement("button");
  btn.type = "button";
  btn.className = "copy";
  btn.textContent = "Copy";
  btn.addEventListener("click", function () {
    var clone = cap.cloneNode(true);
    clone.querySelectorAll(".lbl, .copy").forEach(function (n) { n.remove(); });
    navigator.clipboard.writeText(clone.textContent.trim()).then(function () {
      btn.textContent = "Copied";
      setTimeout(function () { btn.textContent = "Copy"; }, 1400);
    });
  });
  cap.appendChild(btn);
});

// Inside the admin panel these pages render in an iframe and the sidebar
// carries this navigation — the crumbs would fight it.
if (window.self !== window.top) document.documentElement.classList.add("embedded");
