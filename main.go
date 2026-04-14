package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"unicode"

	_ "modernc.org/sqlite" // Driver sin CGO
)

var db *sql.DB

func main() {
	// 1. Conexión a la base de datos
	var err error
	db, err = sql.Open("sqlite", "./saludapp.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// 2. Inicializar tablas y datos base
	initDB()

	// 3. Rutas del API
	http.HandleFunc("/register", registerHandler)
	http.HandleFunc("/login", loginHandler)

	http.HandleFunc("/doctores/filtrar", getDoctoresPorCiudadHandler)
	http.HandleFunc("/agendar", agendarCitaHandler)

	http.HandleFunc("/historial", getHistorialHandler)
	http.HandleFunc("/cancelar", cancelarCitaHandler)

	fmt.Println("Servidor Médico 2026 listo!")
	fmt.Println("Escuchando en http://localhost:8080")

	// El servidor se queda encendido
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func initDB() {
	// Crear tablas
	query := `
	CREATE TABLE IF NOT EXISTS usuarios (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		nombre TEXT, correo TEXT UNIQUE, telefono TEXT, password TEXT
	);
	CREATE TABLE IF NOT EXISTS doctores (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		nombre TEXT, especialidad TEXT, ciudad TEXT, lugar TEXT, consultorio TEXT
	);
	CREATE TABLE IF NOT EXISTS citas (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		usuario_id INTEGER,
		doctor_id INTEGER,
		fecha TEXT,
		hora TEXT,
		FOREIGN KEY(usuario_id) REFERENCES usuarios(id),
		FOREIGN KEY(doctor_id) REFERENCES doctores(id)
	);
	`

	db.Exec(query)

	// Verificar si hay doctores, si no, insertar los 20
	var count int
	db.QueryRow("SELECT COUNT(*) FROM doctores").Scan(&count)
	if count == 0 {
		fmt.Println("Poblando base de datos de doctores por primera vez...")
		seedDoctores()
	}
}

func seedDoctores() {
	especialidades := []string{"Medicina General", "Odontología", "Pediatría", "Cardiología"}
	ciudades := []string{"Bogotá", "Medellín", "Cali", "Soacha"}
	nombres := []string{"Julián Castro", "Sara Sofía", "Sebastian Velez", "Patricia Luna", "Roberto Gomez", "Camila Torres", "Andrés Marín", "Lucía Méndez", "Ricardo Tapia", "Elena White", "Fernando Soler", "Gloria Trevi", "Mauricio Islas", "Sonia Smith", "Pablo Emilio", "Marta Sánchez", "Fabián Ríos", "Ximena Duque", "Óscar Borda", "Tatiana Ariza"}

	for i, nombre := range nombres {
		ciudad := ciudades[i%len(ciudades)]
		esp := especialidades[i%len(especialidades)]
		db.Exec(`INSERT INTO doctores (nombre, especialidad, ciudad, lugar) VALUES (?, ?, ?, ?)`,
			"Dr(a). "+nombre, esp, ciudad, "Clínica General "+ciudad)
	}
}

func esPasswordSeguro(s string) bool {
	var (
		hasMinLen = len(s) >= 8
		hasUpper  = false
		hasNumber = false
	)
	for _, char := range s {
		if unicode.IsUpper(char) {
			hasUpper = true
		}
		if unicode.IsNumber(char) {
			hasNumber = true
		}
	}
	return hasMinLen && hasUpper && hasNumber
}

func registerHandler(w http.ResponseWriter, r *http.Request) {
	var u struct {
		Nombre   string `json:"nombre"`
		Correo   string `json:"correo"`
		Telefono string `json:"telefono"`
		Password string `json:"password"`
	}
	json.NewDecoder(r.Body).Decode(&u)

	// Validar Correo
	re := regexp.MustCompile(`^[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,4}$`)
	if !re.MatchString(u.Correo) {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{"error": "Email inválido"})
		return
	}

	// Validar Teléfono (Colombia: 3xx...)
	if len(u.Telefono) < 10 {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{"error": "Teléfono debe ser de 10 o 11 dígitos"})
		return
	}

	// Validar Password
	if !esPasswordSeguro(u.Password) {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{"error": "La contraseña no cumple los requisitos de seguridad"})
		return
	}

	// Si todo está bien, guardar en DB...
	_, err := db.Exec(`INSERT INTO usuarios (nombre, correo, telefono, password) VALUES (?, ?, ?, ?)`,
		u.Nombre, u.Correo, u.Telefono, u.Password)

	if err != nil {
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]string{"error": "El correo ya está registrado"})
		return
	}
	w.WriteHeader(201)
}
func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		return
	}

	var creds struct {
		Correo   string `json:"correo"`
		Password string `json:"password"`
	}

	// 1. Decodificar lo que llega del celular
	err := json.NewDecoder(r.Body).Decode(&creds)
	if err != nil {
		log.Println("Error decodificando JSON:", err)
		return
	}

	// 2. ESTO ES LO QUE DEBES MIRAR EN LA TERMINAL
	fmt.Printf("🔍 Intento de login -> Correo: [%s] Clave: [%s]\n", creds.Correo, creds.Password)

	var id int
	var nombre string

	// 3. Buscar en la DB
	err = db.QueryRow("SELECT id, nombre FROM usuarios WHERE correo = ? AND password = ?",
		creds.Correo, creds.Password).Scan(&id, &nombre)

	if err != nil {
		fmt.Println("Credenciales incorrectas o usuario no existe")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "Usuario no encontrado"})
		return
	}

	fmt.Printf("Login exitoso para: %s\n", nombre)
	json.NewEncoder(w).Encode(map[string]interface{}{"id": id, "nombre": nombre})

}

// Handler para filtrar doctores por ciudad
func getDoctoresPorCiudadHandler(w http.ResponseWriter, r *http.Request) {
	// Obtenemos la ciudad desde el parámetro URL: /doctores/filtrar?ciudad=Bogota
	ciudad := r.URL.Query().Get("ciudad")

	rows, err := db.Query("SELECT id, nombre, especialidad, ciudad, lugar, consultorio FROM doctores WHERE ciudad = ?", ciudad)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	var lista []map[string]interface{}
	for rows.Next() {
		var id int
		var nombre, esp, c, lugar, cons string
		rows.Scan(&id, &nombre, &esp, &c, &lugar, &cons)
		lista = append(lista, map[string]interface{}{
			"id":           id,
			"nombre":       nombre,
			"especialidad": esp,
			"ciudad":       c,
			"lugar":        lugar,
			"consultorio":  cons,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(lista)
}

// Handler para crear la cita
func agendarCitaHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "application/json")

	var c struct {
		UsuarioID int    `json:"usuario_id"`
		DoctorID  int    `json:"doctor_id"`
		Fecha     string `json:"fecha"`
		Hora      string `json:"hora"`
	}

	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		w.WriteHeader(400)
		return
	}

	// --- LOG DE DEPURACIÓN ---
	// Esto aparecerá en tu terminal de Go. Mira si los datos llegan idénticos.
	fmt.Printf("Attempt: DocID:%d | Fecha:[%s] | Hora:[%s]\n", c.DoctorID, c.Fecha, c.Hora)

	// 1. VALIDACIÓN CON BÚSQUEDA EXACTA
	var existe int
	// Usamos una consulta limpia
	checkQuery := `SELECT COUNT(*) FROM citas WHERE doctor_id = ? AND fecha = ? AND hora = ?`
	err := db.QueryRow(checkQuery, c.DoctorID, c.Fecha, c.Hora).Scan(&existe)

	if err != nil {
		fmt.Println("Error validando:", err)
		w.WriteHeader(500)
		return
	}

	// ESTA LÍNEA ES CLAVE PARA TU DEPURACIÓN:
	fmt.Printf("🔍 Resultado búsqueda: %d coincidencias encontradas\n", existe)

	if existe > 0 {
		fmt.Println("BLOQUEO ACTIVADO: Cita duplicada detectada")
		w.Header().Set("Content-Type", "application/json") // Asegura que enviamos JSON
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "El doctor ya tiene una cita en este horario preciso.",
		})
		return
	}

	// 2. INSERTAR SI TODO ESTÁ LIMPIO
	_, err = db.Exec("INSERT INTO citas (usuario_id, doctor_id, fecha, hora) VALUES (?, ?, ?, ?)",
		c.UsuarioID, c.DoctorID, c.Fecha, c.Hora)

	if err != nil {
		w.WriteHeader(500)
		return
	}

	fmt.Println("Cita guardada con éxito")
	w.WriteHeader(201)
	json.NewEncoder(w).Encode(map[string]string{"message": "Agendado"})
}

func getHistorialHandler(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("usuario_id")

	// IMPORTANTE: Incluimos c.id para poder borrarla luego
	query := `
        SELECT c.id, c.fecha, c.hora, d.nombre, d.especialidad, d.lugar 
        FROM citas c
        JOIN doctores d ON c.doctor_id = d.id
        WHERE c.usuario_id = ?`

	rows, err := db.Query(query, userID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(500)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()

	var historial []map[string]interface{}
	for rows.Next() {
		var id int
		var fecha, hora, nombre, esp, lugar string
		rows.Scan(&id, &fecha, &hora, &nombre, &esp, &lugar)
		historial = append(historial, map[string]interface{}{
			"id":           id, // Este es el que usaremos para cancelar
			"fecha":        fecha,
			"hora":         hora,
			"doctor":       nombre,
			"especialidad": esp,
			"lugar":        lugar,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	// Si no hay citas, devolvemos un array vacío [] en lugar de nil
	if historial == nil {
		historial = []map[string]interface{}{}
	}
	json.NewEncoder(w).Encode(historial)
}
func cancelarCitaHandler(w http.ResponseWriter, r *http.Request) {
	// Recibimos el ID por URL: /cancelar?id=5
	id := r.URL.Query().Get("id")

	_, err := db.Exec("DELETE FROM citas WHERE id = ?", id)
	if err != nil {
		w.WriteHeader(500)
		return
	}

	w.WriteHeader(200)
	json.NewEncoder(w).Encode(map[string]string{"message": "Cita cancelada"})
}
