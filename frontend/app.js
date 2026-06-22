const logContainer = document.getElementById('log-container');

// Elementos Carros
const vidCars = document.getElementById('webcam-cars');
const canCars = document.getElementById('canvas-cars');
const ctxCars = canCars.getContext('2d');
const emptyCars = document.getElementById('empty-cars');

// Elementos Pedestres
const vidPeds = document.getElementById('webcam-peds');
const canPeds = document.getElementById('canvas-peds');
const ctxPeds = canPeds.getContext('2d');
const emptyPeds = document.getElementById('empty-peds');

// Contadores
let manualCars = 0; let manualPeds = 0;
let realCars = 0; let realPeds = 0;

let model = null;

function log(msg) {
    const p = document.createElement('div');
    p.innerText = `> ${new Date().toLocaleTimeString()} - ${msg}`;
    logContainer.prepend(p);
}

// Carregar IA
log("Carregando IA na Borda (TensorFlow.js)...");
cocoSsd.load().then(loadedModel => {
    model = loadedModel;
    log("IA (Coco-SSD) Carregada!");
    detectLoopCars();
    detectLoopPeds();
});

// Gerenciamento de Midia
function changeSource(type) {
    const select = document.getElementById(`source-${type}`);
    const videoObj = type === 'cars' ? vidCars : vidPeds;
    const emptyObj = type === 'cars' ? emptyCars : emptyPeds;

    if (select.value === 'webcam') {
        emptyObj.style.display = 'none';
        navigator.mediaDevices.getUserMedia({ video: { width: 640, height: 360 } })
            .then(stream => {
                videoObj.srcObject = stream;
                log(`Webcam ativada na via de ${type}`);
            })
            .catch(err => log("Erro na câmera: " + err));
    } else {
        // Para modo upload, apenas reseta a stream atual
        if(videoObj.srcObject) {
            videoObj.srcObject.getTracks().forEach(track => track.stop());
            videoObj.srcObject = null;
        }
        emptyObj.style.display = 'block';
    }
}

function loadVideoFile(type, event) {
    const file = event.target.files[0];
    if(!file) return;
    
    const videoObj = type === 'cars' ? vidCars : vidPeds;
    const emptyObj = type === 'cars' ? emptyCars : emptyPeds;
    const select = document.getElementById(`source-${type}`);
    
    select.value = 'upload'; // força seleção pra upload
    
    // Libera a webcam se estava em uso
    if(videoObj.srcObject) {
        videoObj.srcObject.getTracks().forEach(track => track.stop());
        videoObj.srcObject = null;
    }

    const url = URL.createObjectURL(file);
    videoObj.src = url;
    emptyObj.style.display = 'none';
    log(`Vídeo carregado na via de ${type}: ${file.name}`);
}

// Sincronizar tamanho do canvas com o vídeo quando carregar metadados
vidCars.onloadedmetadata = () => { canCars.width = vidCars.videoWidth; canCars.height = vidCars.videoHeight; };
vidPeds.onloadedmetadata = () => { canPeds.width = vidPeds.videoWidth; canPeds.height = vidPeds.videoHeight; };

// Detecção - Câmera de Carros
function detectLoopCars() {
    if (!model || vidCars.readyState < 2 || vidCars.paused) {
        ctxCars.clearRect(0, 0, canCars.width, canCars.height);
        realCars = 0;
        requestAnimationFrame(detectLoopCars);
        return;
    }

    model.detect(vidCars).then(predictions => {
        ctxCars.clearRect(0, 0, canCars.width, canCars.height);
        let count = 0;

        predictions.forEach(p => {
            const label = p.class;
            // Somente carros nesta câmera
            if (label === "car" || label === "truck" || label === "bus") {
                count++;
                drawBox(ctxCars, p.bbox, label, "#3b82f6");
            }
        });
        realCars = count;
        requestAnimationFrame(detectLoopCars);
    });
}

// Detecção - Câmera de Pedestres
function detectLoopPeds() {
    if (!model || vidPeds.readyState < 2 || vidPeds.paused) {
        ctxPeds.clearRect(0, 0, canPeds.width, canPeds.height);
        realPeds = 0;
        requestAnimationFrame(detectLoopPeds);
        return;
    }

    model.detect(vidPeds).then(predictions => {
        ctxPeds.clearRect(0, 0, canPeds.width, canPeds.height);
        let count = 0;

        predictions.forEach(p => {
            const label = p.class;
            // Somente pessoas nesta câmera
            if (label === "person") {
                count++;
                drawBox(ctxPeds, p.bbox, label, "#a855f7");
            }
        });
        realPeds = count;
        requestAnimationFrame(detectLoopPeds);
    });
}

function drawBox(ctx, bbox, label, color) {
    const [x, y, w, h] = bbox;
    ctx.strokeStyle = color;
    ctx.lineWidth = 4;
    ctx.strokeRect(x, y, w, h);
    
    ctx.fillStyle = color;
    ctx.fillRect(x, y - 24, ctx.measureText(label).width + 10, 24);
    ctx.fillStyle = "white";
    ctx.font = "16px Inter";
    ctx.fillText(label, x + 5, y - 5);
}

// Websocket com Go
const ws = new WebSocket(`ws://${window.location.host}/ws`);

let currentLightState = "Red";

ws.onopen = () => {
    log("WebSocket conectado ao Backend Go!");
    
    // Loop principal (A cada 500ms)
    setInterval(() => {
        // --- DECAY (Esvaziamento Automático de Filas Manuais) ---
        // Se está verde pros carros, a fila manual de carros esvazia (eles passam)
        if (currentLightState === "Green" && manualCars > 0) {
            manualCars--;
        }
        // Se está vermelho pros carros, a fila manual de pedestres esvazia (eles passam)
        if (currentLightState === "Red" && manualPeds > 0) {
            manualPeds--;
        }

        const totalCars = manualCars + realCars;
        const totalPeds = manualPeds + realPeds;

        // Atualiza a tela local (Dashboard)
        document.getElementById('cars-count-display').innerText = totalCars;
        document.getElementById('peds-count-display').innerText = totalPeds;

        ws.send(JSON.stringify({
            image: "",
            manual_cars: totalCars,
            manual_peds: totalPeds
        }));
    }, 500);
};

ws.onmessage = (event) => {
    const data = JSON.parse(event.data);
    if (data.type === "light_state") {
        currentLightState = data.state;
        updateTrafficLight(data.state, data.timer);
    }
};

ws.onclose = () => log("Conexão WebSocket fechada.");

function updateTrafficLight(state, timer) {
    // Luzes de Carro
    document.getElementById('light-red').classList.remove('active');
    document.getElementById('light-yellow').classList.remove('active');
    document.getElementById('light-green').classList.remove('active');

    // Luzes de Pedestre
    document.getElementById('ped-red').classList.remove('active');
    document.getElementById('ped-green').classList.remove('active');
    
    // Display 7 Seg
    const display = document.getElementById('countdown');
    display.innerText = timer < 10 ? '0' + timer : timer;
    display.classList.remove('go');

    // Animação Crosswalk
    const anim = document.getElementById('ped-anim');

    if (state === "Red") {
        document.getElementById('light-red').classList.add('active');
        document.getElementById('ped-green').classList.add('active');
        display.classList.add('go'); // Pedestres podem ir (Display verde)
        
        // Dispara animação do boneco atravessando
        if (!anim.classList.contains('walk')) {
            anim.classList.add('walk');
        }
    } 
    else if (state === "Yellow") {
        document.getElementById('light-yellow').classList.add('active');
        document.getElementById('ped-red').classList.add('active'); // Pedestre já não pode mais entrar
        anim.classList.remove('walk'); // Reseta a animação
    } 
    else if (state === "Green") {
        document.getElementById('light-green').classList.add('active');
        document.getElementById('ped-red').classList.add('active');
        anim.classList.remove('walk'); // Reseta a animação
    }
}

// Fallback
function addCar() { manualCars++; log("Carro manual++"); }
function addPed() { manualPeds++; log("Pedestre manual++"); }
function reset() { manualCars = 0; manualPeds = 0; log("Zerados"); }
